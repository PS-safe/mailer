// Command sendmail sends one message through a mailer backend chosen at
// runtime. It's the library's runnable demo — a CLI, not an HTTP service,
// because a mailer is something you call, not something you POST to.
//
// Usage:
//
//	sendmail -to someone@example.com -subject "hi" -text "hello"
//
// Backend + credentials come from the environment:
//
//	MAILER_BACKEND   memory | smtp | brevo   (default: memory)
//	MAIL_FROM        sender email            (required)
//	MAIL_FROM_NAME   sender display name     (optional)
//
//	smtp:   SMTP_HOST, SMTP_PORT, SMTP_USERNAME, SMTP_PASSWORD
//	brevo:  BREVO_API_KEY
//
// The memory backend sends nothing — it captures the message and prints it,
// so you can exercise the CLI with zero configuration.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/PS-safe/mailer"
	"github.com/PS-safe/mailer/brevo"
	"github.com/PS-safe/mailer/memory"
	"github.com/PS-safe/mailer/smtp"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "sendmail:", err)
		os.Exit(1)
	}
}

func run() error {
	to := flag.String("to", "", "recipient email (required)")
	subject := flag.String("subject", "mailer test", "message subject")
	text := flag.String("text", "", "plain-text body")
	html := flag.String("html", "", "HTML body (optional)")
	flag.Parse()

	if *to == "" {
		return fmt.Errorf("-to is required")
	}
	from := os.Getenv("MAIL_FROM")
	if from == "" {
		return fmt.Errorf("MAIL_FROM is required")
	}
	if *text == "" && *html == "" {
		*text = "This is a test message from github.com/PS-safe/mailer."
	}

	msg := mailer.Message{
		From:    mailer.Address{Name: os.Getenv("MAIL_FROM_NAME"), Email: from},
		To:      []mailer.Address{{Email: *to}},
		Subject: *subject,
		Text:    *text,
		HTML:    *html,
	}

	backend := os.Getenv("MAILER_BACKEND")
	if backend == "" {
		backend = "memory"
	}
	sender, err := openSender(backend)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := sender.Send(ctx, msg); err != nil {
		return err
	}

	fmt.Printf("sent via %s backend -> %s\n", backend, *to)
	if mem, ok := sender.(*memory.Sender); ok {
		captured := mem.Sent()[0]
		fmt.Printf("  (memory backend captured, nothing left the process)\n")
		fmt.Printf("  from:    %s <%s>\n", captured.From.Name, captured.From.Email)
		fmt.Printf("  subject: %s\n", captured.Subject)
	}
	return nil
}

func openSender(backend string) (mailer.Sender, error) {
	switch backend {
	case "memory":
		return memory.New(), nil
	case "brevo":
		key := os.Getenv("BREVO_API_KEY")
		if key == "" {
			return nil, fmt.Errorf("brevo backend needs BREVO_API_KEY")
		}
		return brevo.New(key), nil
	case "smtp":
		host := os.Getenv("SMTP_HOST")
		if host == "" {
			return nil, fmt.Errorf("smtp backend needs SMTP_HOST")
		}
		port, err := strconv.Atoi(os.Getenv("SMTP_PORT"))
		if err != nil {
			return nil, fmt.Errorf("SMTP_PORT must be a number: %v", err)
		}
		return smtp.New(host, port, os.Getenv("SMTP_USERNAME"), os.Getenv("SMTP_PASSWORD")), nil
	default:
		return nil, fmt.Errorf("unknown MAILER_BACKEND %q (want memory, smtp, or brevo)", backend)
	}
}
