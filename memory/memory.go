// Package memory is an in-process Sender for tests and local dev.
//
// It validates messages exactly like a real backend, then captures them in
// a slice instead of sending. Tests assert on Sent(); FailNext simulates a
// backend error so callers can exercise their error paths.
package memory

import (
	"context"
	"sync"

	"github.com/PS-safe/mailer"
)

// Sender records every message passed to Send. Safe for concurrent use.
type Sender struct {
	mu       sync.Mutex
	sent     []mailer.Message
	failNext bool
}

// New returns an empty in-memory Sender.
func New() *Sender { return &Sender{} }

// Send validates m and, unless FailNext armed an error, appends it to the
// captured log.
func (s *Sender) Send(_ context.Context, m mailer.Message) error {
	if err := m.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failNext {
		s.failNext = false
		return mailer.ErrSendFailed
	}
	s.sent = append(s.sent, m)
	return nil
}

// Sent returns a copy of every message captured so far, in send order.
func (s *Sender) Sent() []mailer.Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]mailer.Message, len(s.sent))
	copy(out, s.sent)
	return out
}

// FailNext makes the next Send return mailer.ErrSendFailed instead of
// capturing. Useful for testing a caller's error handling.
func (s *Sender) FailNext() {
	s.mu.Lock()
	s.failNext = true
	s.mu.Unlock()
}

// Reset clears the captured log and any armed failure.
func (s *Sender) Reset() {
	s.mu.Lock()
	s.sent = nil
	s.failNext = false
	s.mu.Unlock()
}
