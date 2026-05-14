package brevo

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PS-safe/mailer"
)

func validMsg() mailer.Message {
	return mailer.Message{
		From:    mailer.Address{Name: "App", Email: "app@example.com"},
		To:      []mailer.Address{{Name: "User", Email: "user@example.com"}},
		Subject: "hello",
		Text:    "hi there",
		HTML:    "<p>hi there</p>",
	}
}

// newTestSender points a Sender at a stub server instead of the real API.
func newTestSender(t *testing.T, handler http.HandlerFunc) *Sender {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	s := New("test-key")
	s.endpoint = srv.URL
	return s
}

func TestSendBuildsCorrectRequest(t *testing.T) {
	var gotAuth, gotContentType string
	var gotBody apiPayload

	s := newTestSender(t, func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("api-key")
		gotContentType = r.Header.Get("Content-Type")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.WriteHeader(http.StatusCreated)
	})

	if err := s.Send(context.Background(), validMsg()); err != nil {
		t.Fatalf("Send = %v, want nil", err)
	}
	if gotAuth != "test-key" {
		t.Errorf("api-key header = %q, want %q", gotAuth, "test-key")
	}
	if gotContentType != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", gotContentType)
	}
	if gotBody.Sender.Email != "app@example.com" || gotBody.To[0].Email != "user@example.com" {
		t.Errorf("payload addresses wrong: %+v", gotBody)
	}
	if gotBody.Subject != "hello" || gotBody.TextContent != "hi there" || gotBody.HTMLContent != "<p>hi there</p>" {
		t.Errorf("payload content wrong: %+v", gotBody)
	}
}

func TestSendErrorDoesNotLeakBody(t *testing.T) {
	// A real Brevo error body has echoed api-key fragments; the returned
	// error must carry the status code only, never the upstream body.
	const secret = "key-fragment-abc123-leaked"
	s := newTestSender(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"message":"`+secret+`"}`)
	})

	err := s.Send(context.Background(), validMsg())
	if !errors.Is(err, mailer.ErrSendFailed) {
		t.Fatalf("Send = %v, want ErrSendFailed", err)
	}
	if strings.Contains(err.Error(), secret) {
		t.Errorf("error leaked the upstream response body: %v", err)
	}
	if !strings.Contains(err.Error(), "401") {
		t.Errorf("error = %q, want it to mention status 401", err.Error())
	}
}

func TestSendValidatesBeforeNetwork(t *testing.T) {
	called := false
	s := newTestSender(t, func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusCreated)
	})

	bad := validMsg()
	bad.To = nil
	if err := s.Send(context.Background(), bad); !errors.Is(err, mailer.ErrInvalidMessage) {
		t.Fatalf("Send(invalid) = %v, want ErrInvalidMessage", err)
	}
	if called {
		t.Error("Send hit the network for a message that should have failed validation")
	}
}
