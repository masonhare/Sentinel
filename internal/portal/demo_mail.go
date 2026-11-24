package portal

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/mail"
	"os"
)

func (s *Server) demoEmail() bool { return s.DemoAccounts || s.DesktopMode == "demo" }

// Guard every outbound path, including recovery, before invoking any transport.
func (e *EmailService) transmit(ctx context.Context, c EmailConfig, password string, to []string, wire []byte) error {
	if !e.server.demoEmail() {
		return e.Send(ctx, c, password, to, wire)
	}
	if err := os.MkdirAll(e.demoMailDir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(e.demoMailDir, "preview-*.eml")
	if err != nil {
		return err
	}
	_, writeErr := f.Write(wire)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

func (e *EmailService) demoPreview(w http.ResponseWriter, r *http.Request, ws string) {
	if !e.server.demoEmail() {
		failure(w, 404, "Preview unavailable")
		return
	}
	var wire []byte
	if err := e.server.Store.db.QueryRowContext(r.Context(), `SELECT wire FROM portal_email_deliveries WHERE workspace=? AND id=? AND state='simulated'`, ws, r.URL.Query().Get("id")).Scan(&wire); err != nil {
		failure(w, 404, "Preview unavailable")
		return
	}
	message, err := mail.ReadMessage(bytes.NewReader(wire))
	if err != nil {
		failure(w, 503, "Preview unavailable")
		return
	}
	_, params, err := mime.ParseMediaType(message.Header.Get("Content-Type"))
	if err != nil {
		failure(w, 503, "Preview unavailable")
		return
	}
	reader := multipart.NewReader(message.Body, params["boundary"])
	text := ""
	attachments := []string{}
	for {
		part, err := reader.NextPart()
		if err != nil {
			break
		}
		if name := part.FileName(); name != "" {
			attachments = append(attachments, name)
			continue
		}
		kind, _, _ := mime.ParseMediaType(part.Header.Get("Content-Type"))
		if kind != "text/plain" {
			continue
		}
		body := io.Reader(part)
		if part.Header.Get("Content-Transfer-Encoding") == "base64" {
			body = base64.NewDecoder(base64.StdEncoding, body)
		}
		raw, err := io.ReadAll(io.LimitReader(body, 1<<20))
		if err == nil {
			text = string(raw)
		}
	}
	subject, _ := new(mime.WordDecoder).DecodeHeader(message.Header.Get("Subject"))
	jsonReply(w, 200, map[string]any{"subject": subject, "to": message.Header.Get("To"), "text": text, "attachments": attachments})
}
