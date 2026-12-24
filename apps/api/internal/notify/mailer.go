package notify

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"

	"alter/internal/platform/config"
)

const sendTimeout = 20 * time.Second

// Email is one message to one member.
type Email struct {
	Key            string // the same on every attempt
	To             string
	Subject        string
	Text           string
	HTML           string
	UnsubscribeURL string
}

// Mailer hands an email to a provider and returns the provider's id for it.
// Errors never contain the address or the content.
type Mailer interface {
	Send(ctx context.Context, m Email) (string, error)
}

// Permanent is an error that a retry cannot fix.
type Permanent struct{ Err error }

func (p Permanent) Error() string { return p.Err.Error() }

// NewMailer uses the configured HTTP provider or the local SMTP server.
func NewMailer(cfg config.Email) Mailer {
	if cfg.CloudflareAPIToken != "" && cfg.CloudflareAccountID != "" {
		return &cloudflareMailer{
			account: cfg.CloudflareAccountID, token: cfg.CloudflareAPIToken, from: cfg.From,
			client: &http.Client{Timeout: sendTimeout, CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			}},
		}
	}
	if cfg.ResendAPIKey != "" {
		return &Resend{Key: cfg.ResendAPIKey, From: cfg.From, URL: "https://api.resend.com/emails",
			Client: &http.Client{Timeout: sendTimeout}}
	}
	return &SMTP{Addr: cfg.SMTPAddr, From: cfg.From}
}

func (m Email) headers() map[string]string {
	return map[string]string{
		"List-Unsubscribe":      "<" + m.UnsubscribeURL + ">",
		"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
	}
}

// Resend sends through the Resend HTTP API.
type Resend struct {
	Key, From, URL string
	Client         *http.Client
}

func (r *Resend) Send(ctx context.Context, m Email) (string, error) {
	body, err := json.Marshal(map[string]any{"from": r.From, "to": []string{m.To}, "subject": m.Subject,
		"html": m.HTML, "text": m.Text, "headers": m.headers()})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.URL, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+r.Key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", m.Key)
	res, err := r.Client.Do(req)
	if err != nil {
		return "", errors.New("resend could not be reached")
	}
	defer res.Body.Close()
	var out struct{ ID, Name string }
	json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&out)
	switch {
	case res.StatusCode < 300:
		return out.ID, nil
	case res.StatusCode == http.StatusConflict && out.Name == "invalid_idempotent_request":
		// An earlier attempt with this key was accepted before we heard back.
		return "", nil
	case res.StatusCode == http.StatusConflict, res.StatusCode == http.StatusTooManyRequests,
		res.StatusCode == http.StatusRequestTimeout, res.StatusCode == http.StatusUnauthorized,
		res.StatusCode == http.StatusForbidden, res.StatusCode >= 500:
		return "", fmt.Errorf("resend answered %d", res.StatusCode)
	}
	return "", Permanent{fmt.Errorf("resend refused with %d", res.StatusCode)}
}

// SMTP sends to a mail server without a password, such as local Mailpit. SMTP has
// no idempotency key. A crash between acceptance and our record can send twice,
// with the same Message-ID, which most mailboxes fold into one.
type SMTP struct{ Addr, From string }

func (s *SMTP) Send(ctx context.Context, m Email) (string, error) {
	from, err := mail.ParseAddress(s.From)
	if err != nil {
		return "", Permanent{errors.New("EMAIL_FROM is not an address")}
	}
	to, err := mail.ParseAddress(m.To)
	if err != nil {
		return "", Permanent{errors.New("the recipient is not an address")}
	}
	sum := sha256.Sum256([]byte(m.Key))
	id := hex.EncodeToString(sum[:16]) + "@" + from.Address[strings.LastIndex(from.Address, "@")+1:]
	raw, err := m.mime(from.String(), to.String(), id)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", s.Addr)
	if err != nil {
		return "", errors.New("the mail server could not be reached")
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	conn.SetDeadline(deadline)
	host, _, _ := net.SplitHostPort(s.Addr)
	if err := submit(conn, host, from.Address, to.Address, raw); err != nil {
		var reply *textproto.Error
		if errors.As(err, &reply) { // the server's text can quote the address
			if reply.Code >= 500 {
				return "", Permanent{fmt.Errorf("the mail server refused with %d", reply.Code)}
			}
			return "", fmt.Errorf("the mail server answered %d", reply.Code)
		}
		return "", errors.New("the mail server closed the connection")
	}
	return id, nil
}

func submit(conn net.Conn, host, from, to string, raw []byte) error {
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer c.Close()
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: host}); err != nil {
			return err
		}
	}
	if err := c.Mail(from); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(raw); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	c.Quit() // the message is accepted already
	return nil
}

func (m Email) mime(from, to, id string) ([]byte, error) {
	var b, body bytes.Buffer
	parts := multipart.NewWriter(&body)
	for _, p := range []struct{ kind, content string }{{"text/plain", m.Text}, {"text/html", m.HTML}} {
		w, err := parts.CreatePart(textproto.MIMEHeader{
			"Content-Type": {p.kind + "; charset=utf-8"}, "Content-Transfer-Encoding": {"quoted-printable"}})
		if err != nil {
			return nil, err
		}
		q := quotedprintable.NewWriter(w)
		if _, err := io.WriteString(q, p.content); err != nil {
			return nil, err
		}
		if err := q.Close(); err != nil {
			return nil, err
		}
	}
	if err := parts.Close(); err != nil {
		return nil, err
	}
	h := m.headers()
	for _, line := range []string{
		"From: " + from, "To: " + to, "Subject: " + mime.QEncoding.Encode("utf-8", oneLine(m.Subject)),
		"Message-ID: <" + id + ">", "Date: " + time.Now().UTC().Format(time.RFC1123Z), "MIME-Version: 1.0",
		"List-Unsubscribe: " + h["List-Unsubscribe"], "List-Unsubscribe-Post: " + h["List-Unsubscribe-Post"],
		"Auto-Submitted: auto-generated",
		"Content-Type: multipart/alternative; boundary=" + parts.Boundary(),
	} {
		b.WriteString(line + "\r\n")
	}
	b.WriteString("\r\n")
	b.Write(body.Bytes())
	return b.Bytes(), nil
}

// oneLine keeps text from adding headers of its own.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
