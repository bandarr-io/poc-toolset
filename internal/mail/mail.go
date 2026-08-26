// Package mail is the outbound-email seam: a narrow interface so the rest of
// the app never imports an SMTP library, and tests substitute a recorder.
//
// Like the AI copilot and object storage, email is optional. With no host
// configured the app returns a Disabled sender: callers still call Send, the
// message is logged rather than delivered, and nothing fails. Email must never
// be load-bearing for an operation the user just performed.
package mail

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"
	"net/smtp"
	"strings"
	"time"
)

// Message is one outbound email. Plain text only: these are short operational
// notes, and text survives every client without a rendering surprise.
type Message struct {
	To      string
	Subject string
	Body    string
}

// Sender delivers mail. Implementations must be safe for concurrent use.
type Sender interface {
	Send(ctx context.Context, m Message) error
	Enabled() bool
}

// Config is the SMTP connection, from the environment.
type Config struct {
	Host     string // e.g. smtp.gmail.com
	Port     string // e.g. 587
	Username string
	Password string
	From     string // the visible From address
	FromName string // display name, optional
}

// Provider picks the delivery mechanism: "ses" uses the AWS credential chain
// already present for Bedrock; anything else means SMTP.
const ProviderSES = "ses"

// New returns an SMTP sender, or the disabled one when unconfigured. Use
// NewFor when the provider may be SES.
func New(cfg Config) Sender {
	if cfg.Host == "" || cfg.From == "" {
		return Disabled{}
	}
	if cfg.Port == "" {
		cfg.Port = "587"
	}
	return &SMTP{cfg: cfg}
}

// NewFor builds the sender named by provider. SES needs only a verified From
// address; SMTP needs a host. Either way, missing config means Disabled.
func NewFor(ctx context.Context, provider string, cfg Config) Sender {
	if provider == ProviderSES {
		if cfg.From == "" {
			return Disabled{}
		}
		s, err := NewSES(ctx, cfg.From, cfg.FromName)
		if err != nil {
			slog.Error("SES unavailable, email disabled", "err", err)
			return Disabled{}
		}
		return s
	}
	return New(cfg)
}

// Disabled logs what would have been sent. The app runs identically without
// an SMTP account; only the delivery is missing.
type Disabled struct{}

func (Disabled) Enabled() bool { return false }
func (Disabled) Send(_ context.Context, m Message) error {
	slog.Info("email not sent (no SMTP configured)", "to", m.To, "subject", m.Subject)
	return nil
}

// SMTP delivers over STARTTLS with PLAIN auth -- what Gmail, Workspace, SES,
// and Resend all accept on port 587.
type SMTP struct {
	cfg Config
}

func (s *SMTP) Enabled() bool { return true }

func (s *SMTP) Send(ctx context.Context, m Message) error {
	if m.To == "" {
		return fmt.Errorf("no recipient")
	}
	from := s.cfg.From
	if s.cfg.FromName != "" {
		from = fmt.Sprintf("%s <%s>", s.cfg.FromName, s.cfg.From)
	}
	// Headers are assembled here rather than by a library so there is one
	// obvious place to see exactly what leaves the building.
	msg := strings.Join([]string{
		"From: " + from,
		"To: " + m.To,
		"Subject: " + m.Subject,
		"Date: " + time.Now().Format(time.RFC1123Z),
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"", m.Body,
	}, "\r\n")

	addr := net.JoinHostPort(s.cfg.Host, s.cfg.Port)
	d := net.Dialer{Timeout: 15 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("dial %s: %w", addr, err)
	}
	defer conn.Close()

	c, err := smtp.NewClient(conn, s.cfg.Host)
	if err != nil {
		return fmt.Errorf("smtp client: %w", err)
	}
	defer c.Close()

	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: s.cfg.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("starttls: %w", err)
		}
	}
	if s.cfg.Username != "" {
		if err := c.Auth(smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, s.cfg.Host)); err != nil {
			return fmt.Errorf("smtp auth: %w", err)
		}
	}
	if err := c.Mail(s.cfg.From); err != nil {
		return fmt.Errorf("mail from: %w", err)
	}
	if err := c.Rcpt(m.To); err != nil {
		return fmt.Errorf("rcpt to: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("data: %w", err)
	}
	if _, err := w.Write([]byte(msg)); err != nil {
		return fmt.Errorf("write body: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("close body: %w", err)
	}
	return c.Quit()
}

// Recorder is the test double: it keeps what it was asked to send.
type Recorder struct {
	Sent []Message
}

func (r *Recorder) Enabled() bool { return true }
func (r *Recorder) Send(_ context.Context, m Message) error {
	r.Sent = append(r.Sent, m)
	return nil
}
