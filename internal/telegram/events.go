package telegram

// EventKind categorizes messages sent from the Telegram layer to the TUI.
type EventKind int

const (
	EventConnected EventKind = iota
	EventDisconnected
	EventAuthRequired
	EventAuthCodeSent
	EventAuthPasswordRequired
	EventAuthSuccess
	EventAuthFailure
	EventDialogsLoading
	EventDialogsLoaded
	EventMessagesLoaded
	EventMessageSent
	EventUpdate
	EventError
)

// AuthStep tells the UI which credential to collect.
type AuthStep string

const (
	AuthStepPhone    AuthStep = "phone"
	AuthStepCode     AuthStep = "code"
	AuthStepPassword AuthStep = "password"
)

// Event is a non-blocking message for the UI event loop.
type Event struct {
	Kind     EventKind
	Message  string
	Step     AuthStep
	Chats    []ChatSummary
	Messages *MessagesPayload
}
