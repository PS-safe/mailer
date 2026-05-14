// Package mailer defines a backend-agnostic transactional email interface.
//
// One Sender interface, multiple backends:
//
//	memory — captures messages in-process (tests, dev)
//	smtp   — any SMTP server (net/smtp); the portable standard
//	brevo  — Brevo HTTP API; free transactional path that accepts a
//	         single email-verified sender without owning a domain
//
// The library never logs and never sends partial output: a Send either
// returns nil or an error. Callers own logging and retry policy.
package mailer

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Address is a named email address. Name is optional; Email is required.
type Address struct {
	Name  string
	Email string
}

// Message is a single transactional email. At least one of Text or HTML
// must be set; a backend sends multipart/alternative when both are present.
type Message struct {
	From    Address
	To      []Address
	Subject string
	Text    string // plain-text body
	HTML    string // optional HTML body
}

// Sender is the contract every backend satisfies. Implementations MUST be
// safe for concurrent use.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

var (
	// ErrInvalidMessage is returned by Send when m fails Validate.
	ErrInvalidMessage = errors.New("mailer: invalid message")

	// ErrSendFailed wraps a backend delivery failure. Backends wrap this
	// with a status code or transport error — never the upstream response
	// body, which can leak credentials.
	ErrSendFailed = errors.New("mailer: send failed")
)

// Validate reports whether m is well-formed enough to attempt delivery.
// Backends call this before doing any network work and return its result
// directly — every non-nil error wraps ErrInvalidMessage, so callers can
// errors.Is against that sentinel while still seeing the specific reason.
// This is the boundary check; backends trust the message past this point.
func (m Message) Validate() error {
	switch {
	case !looksLikeEmail(m.From.Email):
		return fmt.Errorf("%w: From.Email missing or malformed", ErrInvalidMessage)
	case len(m.To) == 0:
		return fmt.Errorf("%w: at least one To recipient required", ErrInvalidMessage)
	case strings.TrimSpace(m.Subject) == "":
		return fmt.Errorf("%w: Subject required", ErrInvalidMessage)
	case m.Text == "" && m.HTML == "":
		return fmt.Errorf("%w: neither Text nor HTML body set", ErrInvalidMessage)
	}
	for _, to := range m.To {
		if !looksLikeEmail(to.Email) {
			return fmt.Errorf("%w: recipient %q has a missing or malformed email", ErrInvalidMessage, to.Email)
		}
	}
	return nil
}

// looksLikeEmail is a deliberately loose syntactic check — enough to catch
// obvious mistakes (empty, no @, no domain dot) without trying to be a full
// RFC 5322 parser. Real deliverability is decided by the receiving server.
func looksLikeEmail(s string) bool {
	if s == "" || len(s) > 254 {
		return false
	}
	at := strings.IndexByte(s, '@')
	if at <= 0 || at == len(s)-1 {
		return false
	}
	dot := strings.LastIndexByte(s, '.')
	return dot > at+1 && dot < len(s)-1
}
