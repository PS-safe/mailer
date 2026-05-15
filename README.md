# mailer

A small, backend-agnostic transactional email library for Go.

```go
import (
    "github.com/PS-safe/mailer"
    "github.com/PS-safe/mailer/brevo"
)

sender := brevo.New(os.Getenv("BREVO_API_KEY"))

err := sender.Send(ctx, mailer.Message{
    From:    mailer.Address{Name: "My App", Email: "app@example.com"},
    To:      []mailer.Address{{Email: "user@example.com"}},
    Subject: "Verify your email",
    Text:    "Your code is 123456",
    HTML:    "<p>Your code is <b>123456</b></p>",
})
```

Swap `brevo.New(...)` for `memory.New()` in tests or `smtp.New(...)` in
prod — the `Sender` interface is all the calling code sees.

## What it gets right

- **One interface, three backends.** `Sender` has a single method, `Send`.
  Calling code never knows which backend it's talking to.
- **Zero dependencies.** Pure standard library — `net/smtp`, `net/http`,
  `mime/quotedprintable`. Nothing to audit, nothing to keep up to date.
- **Validation at the boundary.** Every backend runs `Message.Validate()`
  before any network work; a malformed message fails fast with
  `ErrInvalidMessage` instead of a confusing provider error.
- **Errors never leak the upstream body.** Brevo error payloads have echoed
  api-key fragments and account IDs. The brevo backend returns the status
  code only — a library shouldn't log, and it shouldn't hand you a string
  that's unsafe to log either.
- **The memory backend is a real test double.** It validates exactly like a
  real backend, captures messages for assertions via `Sent()`, and can
  simulate failure with `FailNext()`.
- **multipart/alternative done properly.** When a message has both Text and
  HTML, the smtp backend emits a quoted-printable multipart body so clients
  pick the format they want and UTF-8 survives intact.

## API surface

```go
type Address struct { Name, Email string }

type Message struct {
    From    Address
    To      []Address
    Subject string
    Text    string // plain-text body
    HTML    string // optional HTML body
}

func (m Message) Validate() error // wraps ErrInvalidMessage

type Sender interface {
    Send(ctx context.Context, m Message) error
}
```

## Backends

| Backend | Import | Status | Use for |
|---|---|---|---|
| `memory` | `mailer/memory` | ✅ complete | tests, local dev — captures, sends nothing |
| `smtp`   | `mailer/smtp`   | ✅ complete | any SMTP server; local catchers (MailHog/Mailpit); providers once you have SMTP creds |
| `brevo`  | `mailer/brevo`  | ✅ complete | free transactional path — verifies a single sender by email link, no domain needed |

### Why Brevo specifically

Of the free-tier providers, Brevo is the only one that lets you send to
arbitrary recipients after verifying just **one sender address by email
link** — no DNS domain ownership required. Resend, SendGrid, Mailgun,
Postmark, and SES sandbox all require a verified domain to reach anyone but
yourself. Once you own a domain, add a `resend` backend and migrate; the
`Sender` interface means calling code doesn't change.

## cmd/sendmail

The runnable demo is a CLI, not an HTTP server — a mailer is something you
*call*, not something you POST to.

```bash
# zero config: the memory backend captures and prints, sends nothing
MAIL_FROM=app@example.com go run ./cmd/sendmail -to you@example.com -subject hi -text hello

# real send through Brevo
MAILER_BACKEND=brevo BREVO_API_KEY=xkeysib-... MAIL_FROM=verified@gmail.com \
  go run ./cmd/sendmail -to someone@example.com -subject "hi" -text "hello"
```

## Configuration (env)

| Variable | Backend | Purpose |
|---|---|---|
| `MAILER_BACKEND` | all | `memory` (default), `smtp`, or `brevo` |
| `MAIL_FROM` | all | sender email — required |
| `MAIL_FROM_NAME` | all | sender display name — optional |
| `BREVO_API_KEY` | brevo | API key |
| `SMTP_HOST` / `SMTP_PORT` | smtp | server address |
| `SMTP_USERNAME` / `SMTP_PASSWORD` | smtp | PLAIN auth; omit both for an unauthenticated relay |

## Design decisions worth noting

- **`Send` takes a `context.Context`.** The brevo backend honors it fully
  (`http.NewRequestWithContext`). `net/smtp` has no context-aware dial, so
  the smtp backend honors cancellation at the boundary only — documented,
  not hidden.
- **The library never logs.** A `Send` either returns `nil` or an `error`.
  Logging and retry policy belong to the caller, who has the request
  context the library doesn't.
- **`Validate` owns the error wrapping.** It returns errors that already
  wrap `ErrInvalidMessage`, so every backend is just
  `if err := m.Validate(); err != nil { return err }` — the sentinel
  contract can't be forgotten.
- **No Cc/Bcc/attachments in v0.** They're real, but they widen `Message`
  and every backend's encoding. Shipped the 90% case first; see roadmap.

## Local dev

```bash
go test ./...
MAIL_FROM=a@b.com go run ./cmd/sendmail -to c@d.com -text hi
```

## Future work

- [ ] Cc / Bcc / Reply-To
- [ ] Attachments
- [ ] `resend` backend (once a verified domain is in play)
- [ ] AWS SES backend
- [ ] Context-aware SMTP dial (manual `DialContext` + STARTTLS)
- [ ] Template helper — render Text + HTML from one source
- [ ] MailHog-based integration test for the smtp backend (testcontainers)

## License

MIT
