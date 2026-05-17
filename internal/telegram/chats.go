package telegram

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gotd/td/telegram/message/peer"
	"github.com/gotd/td/telegram/query"
	"github.com/gotd/td/telegram/query/dialogs"
	"github.com/gotd/td/telegram/query/messages"
	"github.com/gotd/td/tg"
)

const maxDialogs = 15

// ChatSummary is a dialog row for the sidebar.
type ChatSummary struct {
	ID       string
	Title    string
	Subtitle string
}

// MessageSummary is a single message for the main pane.
type MessageSummary struct {
	Sender string
	Body   string
	SentAt time.Time
	Self   bool
}

// MessagesPayload is history for one chat.
type MessagesPayload struct {
	ChatID   string
	Messages []MessageSummary
}

func peerKey(p tg.InputPeerClass) (string, error) {
	var k dialogs.DialogKey
	if err := k.FromInputPeer(p); err != nil {
		return "", err
	}
	return fmt.Sprintf("%d:%d:%d", k.Kind, k.ID, k.AccessHash), nil
}

func dialogTitle(ent peer.Entities, p tg.InputPeerClass) string {
	switch v := p.(type) {
	case *tg.InputPeerUser:
		if u, ok := ent.User(v.UserID); ok {
			name := strings.TrimSpace(u.FirstName + " " + u.LastName)
			if name != "" {
				return name
			}
			if u.Username != "" {
				return "@" + u.Username
			}
		}
		return fmt.Sprintf("User %d", v.UserID)
	case *tg.InputPeerChat:
		if ch, ok := ent.Chat(v.ChatID); ok {
			return ch.Title
		}
		return fmt.Sprintf("Chat %d", v.ChatID)
	case *tg.InputPeerChannel:
		if ch, ok := ent.Channel(v.ChannelID); ok {
			return ch.Title
		}
		return fmt.Sprintf("Channel %d", v.ChannelID)
	default:
		return "Unknown"
	}
}

func messagePreview(msg tg.NotEmptyMessage) string {
	m, ok := msg.(*tg.Message)
	if !ok {
		return ""
	}
	if text := strings.TrimSpace(m.Message); text != "" {
		if len(text) > 80 {
			return text[:77] + "..."
		}
		return text
	}
	if m.Media != nil {
		return "[media]"
	}
	return ""
}

func fetchDialogs(ctx context.Context, api *tg.Client) ([]ChatSummary, map[string]tg.InputPeerClass, error) {
	iter := query.GetDialogs(api).BatchSize(100).Iter()
	var elems []dialogs.Elem

	for iter.Next(ctx) {
		el := iter.Value()
		if el.Deleted() {
			continue
		}
		elems = append(elems, el)
		if len(elems) >= maxDialogs {
			break
		}
	}
	if err := iter.Err(); err != nil {
		return nil, nil, err
	}

	peers := make(map[string]tg.InputPeerClass, len(elems))
	out := make([]ChatSummary, 0, len(elems))

	for _, el := range elems {
		id, err := peerKey(el.Peer)
		if err != nil {
			continue
		}
		peers[id] = el.Peer
		out = append(out, ChatSummary{
			ID:       id,
			Title:    dialogTitle(el.Entities, el.Peer),
			Subtitle: messagePreview(el.Last),
		})
	}
	return out, peers, nil
}

func fetchMessages(ctx context.Context, api *tg.Client, inputPeer tg.InputPeerClass, selfID int64, limit int) ([]MessageSummary, error) {
	// Only fetch messages from the last 24 hours
	oneDayAgo := time.Now().Add(-24 * time.Hour)
	
	iter := messages.NewQueryBuilder(api).GetHistory(inputPeer).BatchSize(limit).Iter()
	var elems []messages.Elem

	for iter.Next(ctx) {
		elem := iter.Value()
		// Check if message is from the last day
		if msg, ok := elem.Msg.(*tg.Message); ok {
			msgTime := time.Unix(int64(msg.Date), 0)
			if msgTime.Before(oneDayAgo) {
				// Stop fetching older messages
				break
			}
		}
		elems = append(elems, elem)
	}
	if err := iter.Err(); err != nil {
		return nil, err
	}

	// API returns newest first; show oldest at top.
	out := make([]MessageSummary, 0, len(elems))
	for i := len(elems) - 1; i >= 0; i-- {
		m, ok := elems[i].Msg.(*tg.Message)
		if !ok {
			continue
		}
		out = append(out, MessageSummary{
			Sender: senderName(elems[i].Entities, m, selfID),
			Body:   messageBody(m),
			SentAt: time.Unix(int64(m.Date), 0),
			Self:   m.Out,
		})
	}
	return out, nil
}

func messageBody(m *tg.Message) string {
	if text := strings.TrimSpace(m.Message); text != "" {
		return text
	}
	if m.Media != nil {
		return "[media]"
	}
	return ""
}

func senderName(ent peer.Entities, m *tg.Message, selfID int64) string {
	if m.Out {
		return "you"
	}
	from := m.FromID
	if from == nil {
		return "?"
	}
	switch p := from.(type) {
	case *tg.PeerUser:
		if p.UserID == selfID {
			return "you"
		}
		if u, ok := ent.User(p.UserID); ok {
			name := strings.TrimSpace(u.FirstName + " " + u.LastName)
			if name != "" {
				return name
			}
			if u.Username != "" {
				return u.Username
			}
		}
		return fmt.Sprintf("user:%d", p.UserID)
	case *tg.PeerChannel:
		if ch, ok := ent.Channel(p.ChannelID); ok {
			return ch.Title
		}
	}
	return "?"
}
