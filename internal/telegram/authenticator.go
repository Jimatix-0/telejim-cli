package telegram

import (
	"context"
	"errors"
	"strings"

	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/tg"
)

// UIAuthenticator collects credentials through the TUI instead of stdin.
type UIAuthenticator struct {
	client *Client
	phone  string
}

func (a *UIAuthenticator) prompt(ctx context.Context, step AuthStep, message string, kind EventKind) (string, error) {
	a.client.emit(Event{Kind: kind, Message: message, Step: step})
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case value := <-a.client.authReply:
		return strings.TrimSpace(value), nil
	}
}

func (a *UIAuthenticator) Phone(ctx context.Context) (string, error) {
	if p := strings.TrimSpace(a.phone); p != "" {
		return p, nil
	}
	return a.prompt(ctx, AuthStepPhone, "Enter phone in international format (e.g. +1234567890):", EventAuthRequired)
}

func (a *UIAuthenticator) Code(ctx context.Context, _ *tg.AuthSentCode) (string, error) {
	return a.prompt(ctx, AuthStepCode, "Enter the login code from SMS or Telegram:", EventAuthCodeSent)
}

func (a *UIAuthenticator) Password(ctx context.Context) (string, error) {
	return a.prompt(ctx, AuthStepPassword, "Enter your 2FA password:", EventAuthPasswordRequired)
}

func (a *UIAuthenticator) SignUp(ctx context.Context) (auth.UserInfo, error) {
	return auth.UserInfo{}, errors.New("sign up not supported; create an account in the official app first")
}

func (a *UIAuthenticator) AcceptTermsOfService(ctx context.Context, tos tg.HelpTermsOfService) error {
	return &auth.SignUpRequired{TermsOfService: tos}
}
