package memory_test

import (
	"context"
	"errors"
	"testing"

	"github.com/PS-safe/mailer"
	"github.com/PS-safe/mailer/memory"
)

func validMsg() mailer.Message {
	return mailer.Message{
		From:    mailer.Address{Name: "App", Email: "app@example.com"},
		To:      []mailer.Address{{Email: "user@example.com"}},
		Subject: "hello",
		Text:    "hi",
	}
}

func TestCapturesSentMessages(t *testing.T) {
	s := memory.New()
	ctx := context.Background()

	if err := s.Send(ctx, validMsg()); err != nil {
		t.Fatalf("Send = %v, want nil", err)
	}
	if err := s.Send(ctx, validMsg()); err != nil {
		t.Fatalf("Send = %v, want nil", err)
	}

	sent := s.Sent()
	if len(sent) != 2 {
		t.Fatalf("Sent() len = %d, want 2", len(sent))
	}
	if sent[0].Subject != "hello" || sent[0].To[0].Email != "user@example.com" {
		t.Errorf("captured message does not match what was sent: %+v", sent[0])
	}
}

func TestSentReturnsCopy(t *testing.T) {
	s := memory.New()
	_ = s.Send(context.Background(), validMsg())

	s.Sent()[0].Subject = "mutated"
	if s.Sent()[0].Subject != "hello" {
		t.Error("mutating the Sent() slice leaked into the Sender's state")
	}
}

func TestFailNext(t *testing.T) {
	s := memory.New()
	ctx := context.Background()

	s.FailNext()
	if err := s.Send(ctx, validMsg()); !errors.Is(err, mailer.ErrSendFailed) {
		t.Fatalf("Send after FailNext = %v, want ErrSendFailed", err)
	}
	// FailNext is one-shot: the next Send succeeds again.
	if err := s.Send(ctx, validMsg()); err != nil {
		t.Fatalf("Send after a consumed FailNext = %v, want nil", err)
	}
	if len(s.Sent()) != 1 {
		t.Errorf("Sent() len = %d, want 1 (the failed send must not be captured)", len(s.Sent()))
	}
}

func TestReset(t *testing.T) {
	s := memory.New()
	_ = s.Send(context.Background(), validMsg())
	s.Reset()
	if len(s.Sent()) != 0 {
		t.Errorf("Sent() len after Reset = %d, want 0", len(s.Sent()))
	}
}
