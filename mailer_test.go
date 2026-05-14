package mailer_test

import (
	"context"
	"errors"
	"testing"

	"github.com/PS-safe/mailer"
	"github.com/PS-safe/mailer/memory"
)

// RunContract exercises the behavior every Sender backend must share: a
// message is validated before any delivery work happens, and a malformed
// message is rejected with ErrInvalidMessage rather than silently sent.
//
// Happy-path delivery is backend-specific (memory captures, smtp/brevo hit
// the network) so it is covered in each backend's own test, not here.
func RunContract(t *testing.T, newSender func() mailer.Sender) {
	t.Helper()
	ctx := context.Background()

	valid := mailer.Message{
		From:    mailer.Address{Name: "App", Email: "app@example.com"},
		To:      []mailer.Address{{Email: "user@example.com"}},
		Subject: "hello",
		Text:    "hi there",
	}

	t.Run("valid_message_accepted", func(t *testing.T) {
		if err := newSender().Send(ctx, valid); err != nil {
			t.Fatalf("Send(valid) = %v, want nil", err)
		}
	})

	bad := map[string]mailer.Message{
		"missing_from": func() mailer.Message { m := valid; m.From = mailer.Address{}; return m }(),
		"malformed_from": func() mailer.Message {
			m := valid
			m.From = mailer.Address{Email: "not-an-email"}
			return m
		}(),
		"no_recipients":  func() mailer.Message { m := valid; m.To = nil; return m }(),
		"malformed_to":   func() mailer.Message { m := valid; m.To = []mailer.Address{{Email: "bad"}}; return m }(),
		"empty_subject":  func() mailer.Message { m := valid; m.Subject = "   "; return m }(),
		"no_body":        func() mailer.Message { m := valid; m.Text = ""; m.HTML = ""; return m }(),
	}
	for name, m := range bad {
		t.Run("rejects_"+name, func(t *testing.T) {
			err := newSender().Send(ctx, m)
			if !errors.Is(err, mailer.ErrInvalidMessage) {
				t.Errorf("Send(%s) = %v, want ErrInvalidMessage", name, err)
			}
		})
	}
}

func TestMemorySender(t *testing.T) {
	RunContract(t, func() mailer.Sender { return memory.New() })
}
