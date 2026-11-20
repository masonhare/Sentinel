package portal

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"project-sentinel/internal/cleanup"
	"strconv"
	"strings"
	"time"
)

// MailFailure contains safe categories only, never SMTP responses or credentials.
type MailFailure struct {
	Category             string
	Temporary, Uncertain bool
}

func (e *MailFailure) Error() string { return e.Category }

func smtpFailure(err error, stage string, uncertain bool) error {
	var response *textproto.Error
	if errors.As(err, &response) {
		return &MailFailure{Category: fmt.Sprintf("SMTP %s rejected (code %d)", stage, response.Code), Temporary: response.Code >= 400 && response.Code < 500}
	}
	return &MailFailure{Category: "SMTP " + stage + " connection failed or timed out", Temporary: !uncertain, Uncertain: uncertain}
}

// SMTPTransmit never authenticates over plaintext or disables certificate checks.
func SMTPTransmit(ctx context.Context, cfg EmailConfig, password string, recipients []string, wire []byte) error {
	return smtpTransmit(ctx, cfg, password, recipients, wire, nil)
}

func smtpTransmit(ctx context.Context, cfg EmailConfig, password string, recipients []string, wire []byte, roots *x509.CertPool) error {
	address := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return smtpFailure(err, "connect", false)
	}
	defer cleanup.Close(conn)
	deadline := time.Now().Add(20 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err = conn.SetDeadline(deadline); err != nil {
		return smtpFailure(err, "deadline", false)
	}
	finish := context.AfterFunc(ctx, func() { cleanup.Close(conn) })
	defer finish()
	tlsCfg := &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12, RootCAs: roots}
	if cfg.Transport == "tls" {
		secure := tls.Client(conn, tlsCfg)
		if err = secure.HandshakeContext(ctx); err != nil {
			return &MailFailure{Category: "SMTP TLS certificate or handshake failed"}
		}
		conn = secure
	}
	client, err := smtp.NewClient(conn, cfg.Host)
	if err != nil {
		return smtpFailure(err, "greeting", false)
	}
	defer cleanup.Close(client)
	if cfg.Transport == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return &MailFailure{Category: "SMTP server does not offer required STARTTLS"}
		}
		if err = client.StartTLS(tlsCfg); err != nil {
			return &MailFailure{Category: "SMTP STARTTLS certificate or handshake failed"}
		}
	}
	if cfg.Username != "" {
		if err = client.Auth(smtp.PlainAuth("", cfg.Username, password, cfg.Host)); err != nil {
			return smtpFailure(err, "authentication", false)
		}
	}
	if err = client.Mail(cfg.From); err != nil {
		return smtpFailure(err, "sender", false)
	}
	for _, recipient := range recipients {
		if err = client.Rcpt(recipient); err != nil {
			return smtpFailure(err, "recipient", false)
		}
	}
	writer, err := client.Data()
	if err != nil {
		return smtpFailure(err, "DATA", false)
	}
	if _, err = writer.Write(wire); err != nil {
		return smtpFailure(err, "message transfer", true)
	}
	if err = writer.Close(); err != nil {
		return smtpFailure(err, "message acceptance", true)
	}
	// DATA's success response establishes acceptance. QUIT failure does not undo it.
	_ = client.Quit()
	return nil
}

func mailWire(cfg EmailConfig, id, subject string, to []string, text string, attachment []byte, at time.Time) ([]byte, error) {
	var body bytes.Buffer
	mixed := multipart.NewWriter(&body)
	part, err := mixed.CreatePart(textproto.MIMEHeader{"Content-Type": {"text/plain; charset=utf-8"}, "Content-Transfer-Encoding": {"base64"}})
	if err != nil {
		return nil, err
	}
	writeBase64(part, []byte(text))
	if len(attachment) > 0 {
		part, err = mixed.CreatePart(textproto.MIMEHeader{"Content-Type": {"text/html; charset=utf-8"}, "Content-Disposition": {`attachment; filename="sentinel-audit.html"`}, "Content-Transfer-Encoding": {"base64"}})
		if err != nil {
			return nil, err
		}
		writeBase64(part, attachment)
	}
	if err = mixed.Close(); err != nil {
		return nil, err
	}
	from := (&mail.Address{Name: cfg.SenderName, Address: cfg.From}).String()
	reply := (&mail.Address{Name: cfg.ManagerName, Address: cfg.ReplyTo}).String()
	header := fmt.Sprintf("From: %s\r\nTo: %s\r\nReply-To: %s\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: <%s@sentinel.local>\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=%q\r\n\r\n", from, strings.Join(to, ", "), reply, mime.QEncoding.Encode("utf-8", subject), at.Format(time.RFC1123Z), id, mixed.Boundary())
	return append([]byte(header), body.Bytes()...), nil
}

func writeBase64(w interface{ Write([]byte) (int, error) }, data []byte) {
	encoded := base64.StdEncoding.EncodeToString(data)
	for len(encoded) > 76 {
		_, _ = w.Write([]byte(encoded[:76] + "\r\n"))
		encoded = encoded[76:]
	}
	_, _ = w.Write([]byte(encoded + "\r\n"))
}
