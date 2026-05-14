// Package brevo is a Sender backed by the Brevo (formerly Sendinblue)
// transactional email HTTP API.
//
// Why Brevo specifically: of the free-tier providers, it is the only one
// that verifies a single sender address by email-link click — no DNS
// domain ownership required. That makes it the practical choice for a
// project sending from a personal Gmail address. Providers that require a
// verified domain (Resend, SendGrid, Mailgun, Postmark, SES) are a better
// fit once you own a domain; add those backends then.
package brevo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/PS-safe/mailer"
)

const defaultEndpoint = "https://api.brevo.com/v3/smtp/email"

// Sender delivers messages through the Brevo API. Safe for concurrent use.
type Sender struct {
	apiKey     string
	httpClient *http.Client
	endpoint   string
}

// Option configures a Sender.
type Option func(*Sender)

// WithHTTPClient overrides the default client (10s timeout). Use it to set
// custom timeouts, transports, or proxies.
func WithHTTPClient(c *http.Client) Option {
	return func(s *Sender) { s.httpClient = c }
}

// New returns a Sender authenticated with apiKey.
func New(apiKey string, opts ...Option) *Sender {
	s := &Sender{
		apiKey:     apiKey,
		httpClient: &http.Client{Timeout: 10 * time.Second},
		endpoint:   defaultEndpoint,
	}
	for _, o := range opts {
		o(s)
	}
	return s
}

type apiAddress struct {
	Name  string `json:"name,omitempty"`
	Email string `json:"email"`
}

type apiPayload struct {
	Sender      apiAddress   `json:"sender"`
	To          []apiAddress `json:"to"`
	Subject     string       `json:"subject"`
	TextContent string       `json:"textContent,omitempty"`
	HTMLContent string       `json:"htmlContent,omitempty"`
}

// Send validates m and POSTs it to the Brevo API.
func (s *Sender) Send(ctx context.Context, m mailer.Message) error {
	if err := m.Validate(); err != nil {
		return err
	}

	payload := apiPayload{
		Sender:      apiAddress{Name: m.From.Name, Email: m.From.Email},
		To:          make([]apiAddress, len(m.To)),
		Subject:     m.Subject,
		TextContent: m.Text,
		HTMLContent: m.HTML,
	}
	for i, to := range m.To {
		payload.To[i] = apiAddress{Name: to.Name, Email: to.Email}
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("%w: brevo: marshal payload: %v", mailer.ErrSendFailed, err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("%w: brevo: build request: %v", mailer.ErrSendFailed, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("api-key", s.apiKey)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("%w: brevo: %v", mailer.ErrSendFailed, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Drain a bounded amount so the connection can be reused, but never
		// surface the body: Brevo error payloads have echoed api-key
		// fragments and account IDs. The status code is all a caller needs;
		// a caller that wants the body can wrap the transport itself.
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		return fmt.Errorf("%w: brevo: status %d", mailer.ErrSendFailed, resp.StatusCode)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}
