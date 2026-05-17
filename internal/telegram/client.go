package telegram

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/go-faster/errors"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/tg"
	"github.com/jamesbrown/telejim-cli/internal/config"
	"go.uber.org/zap"
)

// Client wraps gotd connectivity and publishes lifecycle events to the TUI.
type Client struct {
	cfg       *config.Config
	events    chan Event
	authReply chan string
	loadReq   chan string
	sendReq   chan sendRequest

	peers          map[string]tg.InputPeerClass
	selfID         int64
	lastLoadTime   time.Time
	rateLimitUntil time.Time
}

type sendRequest struct {
	chatID  string
	message string
}

// NewClient creates a client that publishes events to the returned channel.
func NewClient(cfg *config.Config) (*Client, <-chan Event) {
	ch := make(chan Event, 64)
	return &Client{
		cfg:       cfg,
		events:    ch,
		authReply: make(chan string, 1),
		loadReq:   make(chan string, 8),
		sendReq:   make(chan sendRequest, 8),
		peers:     make(map[string]tg.InputPeerClass),
	}, ch
}

// SubmitAuth sends a user-entered credential to the blocked authenticator.
func (c *Client) SubmitAuth(value string) {
	select {
	case c.authReply <- value:
	default:
		log.Print("telegram: auth reply dropped (no pending prompt)")
	}
}

// LoadChat requests message history for a sidebar chat id.
func (c *Client) LoadChat(chatID string) {
	if chatID == "" {
		return
	}
	select {
	case c.loadReq <- chatID:
	default:
		log.Printf("telegram: load queue full, dropping %s", chatID)
	}
}

// SendMessage sends a text message to the specified chat.
func (c *Client) SendMessage(chatID, message string) {
	if chatID == "" || message == "" {
		return
	}
	select {
	case c.sendReq <- sendRequest{chatID: chatID, message: message}:
	default:
		log.Printf("telegram: send queue full, dropping message")
	}
}

// Run starts the async event loop. Cancel ctx to shut down cleanly.
func (c *Client) Run(ctx context.Context) {
	defer close(c.events)

	if c.cfg.Mock || !c.cfg.HasCredentials() {
		c.runMock(ctx)
		return
	}
	c.runLive(ctx)
}

func (c *Client) emit(ev Event) {
	select {
	case c.events <- ev:
	case <-time.After(2 * time.Second):
		log.Printf("telegram: dropped event %v (ui not reading)", ev.Kind)
	}
}

func (c *Client) runMock(ctx context.Context) {
	c.emit(Event{Kind: EventConnected, Message: "mock session"})
	time.Sleep(300 * time.Millisecond)
	c.emit(Event{Kind: EventAuthSuccess, Message: "signed in (mock)"})
	c.emit(Event{Kind: EventDialogsLoaded, Chats: mockChats()})

	ticker := time.NewTicker(8 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			c.emit(Event{Kind: EventDisconnected, Message: "shutdown"})
			return
		case <-ticker.C:
			c.emit(Event{
				Kind:    EventUpdate,
				Message: fmt.Sprintf("mock update at %s", time.Now().Format("15:04:05")),
			})
		}
	}
}

func mockChats() []ChatSummary {
	return []ChatSummary{
		{ID: "mock:1", Title: "# general", Subtitle: "last: see you tonight"},
		{ID: "mock:2", Title: "Alice", Subtitle: "typing…"},
		{ID: "mock:3", Title: "Retro Dev Channel", Subtitle: "new commit pushed"},
	}
}

func (c *Client) runLive(ctx context.Context) {
	c.emit(Event{Kind: EventConnected, Message: "connecting to Telegram…"})

	sessionPath := filepath.Join(c.cfg.SessionDir, "session.json")
	storage := &telegram.FileSessionStorage{Path: sessionPath}
	authenticator := &UIAuthenticator{client: c, phone: c.cfg.Telegram.Phone}

	client := telegram.NewClient(c.cfg.Telegram.APIID, c.cfg.Telegram.APIHash, telegram.Options{
		SessionStorage: storage,
		Logger:         zap.NewNop(),
	})

	err := client.Run(ctx, func(ctx context.Context) error {
		flow := auth.NewFlow(authenticator, auth.SendCodeOptions{})
		if err := client.Auth().IfNecessary(ctx, flow); err != nil {
			c.emit(Event{Kind: EventAuthFailure, Message: err.Error()})
			return err
		}

		self, err := client.Self(ctx)
		if err != nil {
			c.emit(Event{Kind: EventError, Message: err.Error()})
			return err
		}
		c.selfID = self.ID

		name := self.FirstName
		if self.Username != "" {
			name = fmt.Sprintf("%s (@%s)", name, self.Username)
		}
		c.emit(Event{Kind: EventAuthSuccess, Message: "signed in as " + name})

		api := client.API()
		c.emit(Event{Kind: EventDialogsLoading, Message: "loading chats…"})
		chats, peers, err := fetchDialogs(ctx, api)
		if err != nil {
			c.emit(Event{Kind: EventError, Message: "dialogs: " + err.Error()})
			return err
		}
		c.peers = peers
		c.emit(Event{Kind: EventDialogsLoaded, Message: fmt.Sprintf("%d chats", len(chats)), Chats: chats})

		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case chatID := <-c.loadReq:
				c.loadMessages(ctx, api, chatID)
			case req := <-c.sendReq:
				c.sendMessage(ctx, api, req.chatID, req.message)
			}
		}
	})

	if err != nil && !errors.Is(err, context.Canceled) {
		c.emit(Event{Kind: EventError, Message: err.Error()})
	}
	c.emit(Event{Kind: EventDisconnected, Message: "shutdown"})
}

func (c *Client) loadMessages(ctx context.Context, api *tg.Client, chatID string) {
	// Check if we're rate limited
	if time.Now().Before(c.rateLimitUntil) {
		remaining := time.Until(c.rateLimitUntil).Round(time.Second)
		c.emit(Event{Kind: EventError, Message: fmt.Sprintf("rate limited, please wait %v", remaining)})
		return
	}

	// Throttle requests to avoid triggering rate limits (minimum 2 seconds between loads)
	minDelay := 2 * time.Second
	if time.Since(c.lastLoadTime) < minDelay {
		time.Sleep(minDelay - time.Since(c.lastLoadTime))
	}
	c.lastLoadTime = time.Now()

	peer, ok := c.peers[chatID]
	if !ok {
		c.emit(Event{Kind: EventError, Message: "unknown chat: " + chatID})
		return
	}

	msgs, err := fetchMessages(ctx, api, peer, c.selfID, 15)
	if err != nil {
		// Check if this is a FLOOD_WAIT error
		if waitSeconds := parseFloodWait(err); waitSeconds > 0 {
			c.rateLimitUntil = time.Now().Add(time.Duration(waitSeconds) * time.Second)
			msg := fmt.Sprintf("rate limited by Telegram for %d seconds - please wait", waitSeconds)
			c.emit(Event{Kind: EventError, Message: msg})
			log.Printf("telegram: FLOOD_WAIT %d seconds", waitSeconds)
			return
		}
		c.emit(Event{Kind: EventError, Message: "history: " + err.Error()})
		return
	}
	c.emit(Event{
		Kind: EventMessagesLoaded,
		Messages: &MessagesPayload{
			ChatID:   chatID,
			Messages: msgs,
		},
	})
}

func (c *Client) sendMessage(ctx context.Context, api *tg.Client, chatID, text string) {
	peer, ok := c.peers[chatID]
	if !ok {
		c.emit(Event{Kind: EventError, Message: "unknown chat: " + chatID})
		return
	}

	_, err := api.MessagesSendMessage(ctx, &tg.MessagesSendMessageRequest{
		Peer:    peer,
		Message: text,
		RandomID: time.Now().UnixNano(),
	})
	if err != nil {
		c.emit(Event{Kind: EventError, Message: "send failed: " + err.Error()})
		log.Printf("telegram: send error: %v", err)
		return
	}

	// Emit message sent event with chatID so UI can auto-reload
	c.emit(Event{Kind: EventMessageSent, Message: chatID})
}

// parseFloodWait extracts the wait time in seconds from a FLOOD_WAIT error.
// Returns 0 if not a flood wait error.
func parseFloodWait(err error) int {
	if err == nil {
		return 0
	}
	// Match patterns like "FLOOD_WAIT (24)" or "FLOOD_WAIT_24"
	re := regexp.MustCompile(`FLOOD_WAIT[_ ](?:\()?(\d+)(?:\))?`)
	matches := re.FindStringSubmatch(err.Error())
	if len(matches) > 1 {
		if seconds, err := strconv.Atoi(matches[1]); err == nil {
			return seconds
		}
	}
	return 0
}
