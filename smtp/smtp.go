// Package smtp is a Sender backed by any SMTP server (net/smtp).
//
// This is the portable backend: every provider speaks SMTP, and a local
// catch-all (MailHog, Mailpit) speaks it too. For a free transactional
// path that accepts a personal sender without a verified domain, see the
// brevo backend instead.
package smtp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"github.com/PS-safe/mailer"
)

// Sender delivers messages through one SMTP server. Safe for concurrent use:
// net/smtp opens a fresh connection per Send.
type Sender struct {
	addr string // host:port
	host string // host alone, for PlainAuth's TLS server-name check
	auth smtp.Auth
}

// New returns a Sender for the SMTP server at host:port. username/password
// are used for PLAIN auth (the near-universal choice for submission on 587).
// Pass empty credentials for an unauthenticated relay (e.g. a local catcher).
func New(host string, port int, username, password string) *Sender {
	var auth smtp.Auth
	if username != "" || password != "" {
		auth = smtp.PlainAuth("", username, password, host)
	}
	return &Sender{
		addr: net.JoinHostPort(host, strconv.Itoa(port)),
		host: host,
		auth: auth,
	}
}

// Send validates m, builds an RFC 5322 message, and delivers it. net/smtp's
// SendMail upgrades to STARTTLS automatically when the server advertises it.
func (s *Sender) Send(ctx context.Context, m mailer.Message) error {
	if err := m.Validate(); err != nil {
		return err
	}
	// net/smtp has no context-aware dial, so honor cancellation at the
	// boundary only. Mid-flight cancellation is a roadmap item.
	if err := ctx.Err(); err != nil {
		return err
	}

	recipients := make([]string, len(m.To))
	for i, to := range m.To {
		recipients[i] = to.Email
	}
	if err := smtp.SendMail(s.addr, s.auth, m.From.Email, recipients, buildMIME(m)); err != nil {
		return fmt.Errorf("%w: smtp: %v", mailer.ErrSendFailed, err)
	}
	return nil
}

// buildMIME renders m as an RFC 5322 message. When both bodies are present
// it emits multipart/alternative so clients pick HTML or text themselves.
func buildMIME(m mailer.Message) []byte {
	var b strings.Builder

	tos := make([]string, len(m.To))
	for i, to := range m.To {
		tos[i] = (&mail.Address{Name: to.Name, Address: to.Email}).String()
	}
	fmt.Fprintf(&b, "From: %s\r\n", (&mail.Address{Name: m.From.Name, Address: m.From.Email}).String())
	fmt.Fprintf(&b, "To: %s\r\n", strings.Join(tos, ", "))
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", m.Subject))
	fmt.Fprintf(&b, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	b.WriteString("MIME-Version: 1.0\r\n")

	switch {
	case m.HTML != "" && m.Text != "":
		boundary := randomBoundary()
		fmt.Fprintf(&b, "Content-Type: multipart/alternative; boundary=%q\r\n\r\n", boundary)
		writePart(&b, boundary, "text/plain", m.Text)
		writePart(&b, boundary, "text/html", m.HTML)
		fmt.Fprintf(&b, "--%s--\r\n", boundary)
	case m.HTML != "":
		writeSingle(&b, "text/html", m.HTML)
	default:
		writeSingle(&b, "text/plain", m.Text)
	}
	return []byte(b.String())
}

func writeSingle(b *strings.Builder, contentType, body string) {
	fmt.Fprintf(b, "Content-Type: %s; charset=utf-8\r\n", contentType)
	b.WriteString("Content-Transfer-Encoding: quoted-printable\r\n\r\n")
	writeQP(b, body)
}

func writePart(b *strings.Builder, boundary, contentType, body string) {
	fmt.Fprintf(b, "--%s\r\n", boundary)
	fmt.Fprintf(b, "Content-Type: %s; charset=utf-8\r\n", contentType)
	b.WriteString("Content-Transfer-Encoding: quoted-printable\r\n\r\n")
	writeQP(b, body)
	b.WriteString("\r\n")
}

// writeQP quoted-printable-encodes body — keeps UTF-8 intact and respects
// the 76-column line limit so servers don't reject or mangle the message.
func writeQP(b *strings.Builder, body string) {
	w := quotedprintable.NewWriter(b)
	_, _ = w.Write([]byte(body))
	_ = w.Close()
}

func randomBoundary() string {
	var buf [16]byte
	_, _ = rand.Read(buf[:])
	return "mailer-" + hex.EncodeToString(buf[:])
}
