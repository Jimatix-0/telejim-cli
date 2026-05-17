package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	tg "github.com/jamesbrown/telejim-cli/internal/telegram"
)

type chat struct {
	id       string
	title    string
	subtitle string
}

type message struct {
	sender string
	body   string
	sentAt time.Time
	self   bool
}

// Model is the Bubble Tea application state.
type Model struct {
	width, height   int
	chats           []chat
	messages        map[string][]message
	selected        int
	lastLoadedChat  string
	status          string
	authHint        string
	authActive      bool
	authMasked      bool
	authInput       string
	inputActive     bool
	messageInput    string
	tgEvents        <-chan tg.Event
	tgClient        *tg.Client
}

// NewModel builds the TUI. Mock mode seeds sample data; live mode starts empty.
func NewModel(tgEvents <-chan tg.Event, tgClient *tg.Client, mock bool) Model {
	m := Model{
		messages: make(map[string][]message),
		selected: 0,
		status:   "connecting…",
		tgEvents: tgEvents,
		tgClient: tgClient,
	}
	if mock {
		m.chats = mockChats()
		m.messages = mockMessages()
	}
	return m
}

func mockChats() []chat {
	return []chat{
		{id: "mock:1", title: "# general", subtitle: "last: see you tonight"},
		{id: "mock:2", title: "Alice", subtitle: "typing…"},
		{id: "mock:3", title: "Retro Dev Channel", subtitle: "new commit pushed"},
	}
}

func mockMessages() map[string][]message {
	return map[string][]message{
		"mock:1": {
			{sender: "system", body: "*** Welcome to Telejim (mock) ***", sentAt: time.Now().Add(-2 * time.Hour)},
			{sender: "alice", body: "anyone around?", sentAt: time.Now().Add(-90 * time.Minute)},
		},
		"mock:2": {
			{sender: "alice", body: "did you wire gotd yet?", sentAt: time.Now().Add(-20 * time.Minute)},
		},
	}
}

type tgEventMsg tg.Event

type tgClosedMsg struct{}

func (m Model) Init() tea.Cmd {
	return waitForTGEvent(m.tgEvents)
}

func waitForTGEvent(ch <-chan tg.Event) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return tgClosedMsg{}
		}
		return tgEventMsg(ev)
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tea.KeyMsg:
		if m.authActive {
			return m.updateAuthInput(msg)
		}
		if m.inputActive {
			return m.updateMessageInput(msg)
		}
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "up", "k":
			if m.selected > 0 {
				m.selected--
			}
		case "down", "j":
			if m.selected < len(m.chats)-1 {
				m.selected++
			}
		case "enter":
			// Manually load messages for selected chat
			m.requestChatLoad()
		case "r":
			// Force refresh (bypass already-loaded check)
			m.lastLoadedChat = ""
			m.requestChatLoad()
		case "i":
			// Enter input mode to compose message
			if len(m.chats) > 0 {
				m.inputActive = true
				m.messageInput = ""
				m.status = "composing message…"
			}
		}
		return m, nil

	case tgEventMsg:
		m = m.applyTGEvent(tg.Event(msg))
		return m, waitForTGEvent(m.tgEvents)

	case tgClosedMsg:
		m.status = "telegram disconnected"
		return m, nil
	}
	return m, nil
}

func (m *Model) requestChatLoad() {
	id := m.activeChatID()
	if id != "" && id != m.lastLoadedChat {
		m.tgClient.LoadChat(id)
	}
}

func (m Model) updateAuthInput(msg tea.KeyMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c", "q":
		return m, tea.Quit
	case "enter":
		if m.authInput != "" {
			m.tgClient.SubmitAuth(m.authInput)
			m.authInput = ""
		}
	case "esc":
		m.authActive = false
		m.authInput = ""
		m.authHint = ""
		m.status = "auth cancelled"
	case "backspace", "ctrl+h":
		if len(m.authInput) > 0 {
			m.authInput = m.authInput[:len(m.authInput)-1]
		}
	default:
		if len(msg.Runes) > 0 {
			m.authInput += string(msg.Runes)
		}
	}
	return m, nil
}

func (m Model) updateMessageInput(msg tea.KeyMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c", "q":
		return m, tea.Quit
	case "enter":
		if m.messageInput != "" {
			chatID := m.activeChatID()
			m.tgClient.SendMessage(chatID, m.messageInput)
			m.messageInput = ""
			m.inputActive = false
			m.status = "message sent"
		}
	case "esc":
		m.inputActive = false
		m.messageInput = ""
		m.status = "message cancelled"
	case "backspace", "ctrl+h":
		if len(m.messageInput) > 0 {
			m.messageInput = m.messageInput[:len(m.messageInput)-1]
		}
	default:
		if len(msg.Runes) > 0 {
			m.messageInput += string(msg.Runes)
		}
	}
	return m, nil
}

func (m Model) applyTGEvent(ev tg.Event) Model {
	switch ev.Kind {
	case tg.EventConnected:
		m.status = ev.Message
	case tg.EventAuthRequired:
		m.beginAuth(ev, false)
	case tg.EventAuthCodeSent:
		m.beginAuth(ev, false)
	case tg.EventAuthPasswordRequired:
		m.beginAuth(ev, true)
	case tg.EventAuthSuccess:
		m.authActive = false
		m.authInput = ""
		m.authMasked = false
		m.authHint = ""
		m.status = ev.Message
	case tg.EventDialogsLoading:
		m.status = ev.Message
	case tg.EventDialogsLoaded:
		m.chats = summariesToChats(ev.Chats)
		m.messages = make(map[string][]message)
		m.selected = 0
		m.lastLoadedChat = ""
		m.status = ev.Message
		// Don't auto-load messages anymore - user must press Enter
	case tg.EventMessagesLoaded:
		if ev.Messages != nil {
			m.messages[ev.Messages.ChatID] = summariesToMessages(ev.Messages.Messages)
			m.lastLoadedChat = ev.Messages.ChatID
		}
	case tg.EventMessageSent:
		// Auto-reload messages after sending
		chatID := ev.Message
		if chatID != "" && chatID == m.activeChatID() {
			m.lastLoadedChat = "" // Force reload
			m.requestChatLoad()
		}
	case tg.EventAuthFailure, tg.EventError:
		m.authActive = false
		m.authInput = ""
		m.status = fmt.Sprintf("error: %s", ev.Message)
	case tg.EventUpdate:
		m.status = ev.Message
	case tg.EventDisconnected:
		m.status = ev.Message
	}
	return m
}

func summariesToChats(in []tg.ChatSummary) []chat {
	out := make([]chat, len(in))
	for i, c := range in {
		out[i] = chat{id: c.ID, title: c.Title, subtitle: c.Subtitle}
	}
	return out
}

func summariesToMessages(in []tg.MessageSummary) []message {
	out := make([]message, len(in))
	for i, msg := range in {
		out[i] = message{
			sender: msg.Sender,
			body:   msg.Body,
			sentAt: msg.SentAt,
			self:   msg.Self,
		}
	}
	return out
}

func (m *Model) beginAuth(ev tg.Event, masked bool) {
	m.authActive = true
	m.authMasked = masked
	m.authInput = ""
	m.authHint = ev.Message
	m.status = "auth: type your answer and press Enter"
}

func (m Model) activeChatID() string {
	if len(m.chats) == 0 {
		return ""
	}
	return m.chats[m.selected].id
}

func (m Model) View() string {
	if m.width == 0 {
		return "initializing telejim…\n"
	}

	const (
		statusH = 1
		titleH  = 1
	)
	bodyH := m.height - statusH - titleH
	if bodyH < 4 {
		bodyH = 4
	}

	sidebarW := m.width / 3
	if sidebarW < 24 {
		sidebarW = 24
	}
	if sidebarW > m.width-20 {
		sidebarW = m.width - 20
	}
	mainW := m.width - sidebarW - 1
	if mainW < 20 {
		mainW = 20
	}

	title := styleTitle.Render(" TELEJIM ") + strings.Repeat("─", max(0, m.width-lipgloss.Width(" TELEJIM ")-1))

	sidebar := m.renderSidebar(sidebarW, bodyH)
	main := m.renderMain(mainW, bodyH)

	row := lipgloss.JoinHorizontal(lipgloss.Top, sidebar, main)

	status := m.renderStatus()
	return styleApp.Render(lipgloss.JoinVertical(lipgloss.Left, title, row, status))
}

func (m Model) renderSidebar(w, h int) string {
	var b strings.Builder
	b.WriteString(styleHeader.Render(" CHATS "))
	b.WriteString("\n")

	if len(m.chats) == 0 {
		b.WriteString(styleChatItem.Render("  (loading…)"))
		b.WriteString("\n")
	} else {
		for i, c := range m.chats {
			line := fmt.Sprintf("%-18s %s", truncate(c.title, 18), truncate(c.subtitle, 12))
			if i == m.selected {
				b.WriteString(styleChatSelected.Width(w - 4).Render(line))
			} else {
				b.WriteString(styleChatItem.Render(line))
			}
			b.WriteString("\n")
		}
	}

	return styleSidebar.Width(w).Height(h).Render(b.String())
}

func (m Model) renderMain(w, h int) string {
	chatID := m.activeChatID()
	msgs := m.messages[chatID]

	var title string
	if m.selected < len(m.chats) {
		title = m.chats[m.selected].title
	}

	var b strings.Builder
	b.WriteString(styleHeader.Render(" " + title + " "))
	b.WriteString("\n")
	b.WriteString(strings.Repeat("─", max(10, w-4)))
	b.WriteString("\n")

	if len(m.chats) == 0 {
		b.WriteString(styleMessageOther.Render("Waiting for chats…"))
		b.WriteString("\n")
	} else if len(msgs) == 0 && !m.authActive {
		b.WriteString(styleMessageOther.Render("Press Enter to load messages (last 24 hours)"))
		b.WriteString("\n")
	}

	for _, msg := range msgs {
		ts := msg.sentAt.Format("15:04")
		prefix := fmt.Sprintf("[%s] %s: ", ts, msg.sender)
		style := styleMessageOther
		if msg.self {
			style = styleMessageUser
		}
		line := prefix + msg.body
		b.WriteString(style.Render(wrapLine(line, w-4)))
		b.WriteString("\n")
	}

	if m.authHint != "" || m.authActive {
		b.WriteString("\n")
		b.WriteString(styleHeader.Render(" AUTH "))
		b.WriteString("\n")
		if m.authHint != "" {
			b.WriteString(styleMessageUser.Render(wrapLine(m.authHint, w-4)))
			b.WriteString("\n")
		}
		if m.authActive {
			display := m.authInput
			if m.authMasked {
				display = strings.Repeat("*", len(m.authInput))
			}
			b.WriteString(styleMessageOther.Render("> " + display + "█"))
			b.WriteString("\n")
		}
	}

	if m.inputActive {
		b.WriteString("\n")
		b.WriteString(styleHeader.Render(" COMPOSE MESSAGE "))
		b.WriteString("\n")
		b.WriteString(styleMessageUser.Render("> " + m.messageInput + "█"))
		b.WriteString("\n")
	}

	content := b.String()
	lines := strings.Split(content, "\n")
	if len(lines) > h-2 {
		lines = lines[len(lines)-(h-2):]
		content = strings.Join(lines, "\n")
	}

	return styleMain.Width(w).Height(h).Render(content)
}

func (m Model) renderStatus() string {
	hint := " j/k ↑↓ · Enter/r refresh · i compose · q quit "
	if m.authActive {
		hint = " Enter submit · Esc cancel · q quit "
	}
	if m.inputActive {
		hint = " Enter send · Esc cancel · q quit "
	}
	return styleStatusBar.Width(m.width).Render(
		truncate(m.status, m.width-len(hint)-2) + hint,
	)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	if n <= 3 {
		return s[:n]
	}
	return s[:n-3] + "..."
}

func wrapLine(s string, width int) string {
	if width <= 0 || len(s) <= width {
		return s
	}
	var parts []string
	for len(s) > width {
		parts = append(parts, s[:width])
		s = s[width:]
	}
	if s != "" {
		parts = append(parts, s)
	}
	return strings.Join(parts, "\n")
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
