package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"time"
)

// MaxAlbum is the most documents one sendMediaGroup takes (Bot API,
// LOOKUP 2026-11-20: "must include 2-10 items"; documents group only with
// documents).
const MaxAlbum = 10

// MaxCaption is the caption limit of a document (characters).
const MaxCaption = 1024

// Upload is one file to upload.
type Upload struct {
	Name    string // file name the recipient sees
	Data    []byte
	Caption string // optional
}

// SendDocuments uploads docs to chatID: albums of up to MaxAlbum documents
// (sendMediaGroup), a single one with sendDocument. On 429 each request
// waits retry_after once (at most a minute) and tries again.
func (t *Telegram) SendDocuments(ctx context.Context, chatID string, docs []Upload) error {
	for start := 0; start < len(docs); start += MaxAlbum {
		part := docs[start:min(start+MaxAlbum, len(docs))]
		if err := t.retry429(ctx, func() error { return t.uploadAlbum(ctx, chatID, part) }); err != nil {
			return err
		}
	}
	return nil
}

func (t *Telegram) retry429(ctx context.Context, do func() error) error {
	err := do()
	if e, ok := err.(*APIError); ok && e.Code == http.StatusTooManyRequests && e.RetryAfter > 0 {
		wait := min(time.Duration(e.RetryAfter)*time.Second, maxRetryAfter)
		select {
		case <-ctx.Done():
			return fmt.Errorf("%w (stopped: %w)", err, ctx.Err())
		case <-time.After(wait):
		}
		err = do()
	}
	return err
}

type inputMedia struct {
	Type    string `json:"type"`
	Media   string `json:"media"`
	Caption string `json:"caption,omitempty"`
}

func (t *Telegram) uploadAlbum(ctx context.Context, chatID string, docs []Upload) error {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fields := map[string]string{"chat_id": chatID}
	method := "sendMediaGroup"
	if len(docs) == 1 {
		method = "sendDocument"
		if c := cutTo(docs[0].Caption, MaxCaption); c != "" {
			fields["caption"] = c
		}
	} else {
		media := make([]inputMedia, len(docs))
		for i, d := range docs {
			media[i] = inputMedia{Type: "document", Media: fmt.Sprintf("attach://file%d", i), Caption: cutTo(d.Caption, MaxCaption)}
		}
		raw, err := json.Marshal(media)
		if err != nil {
			return fmt.Errorf("telegram %s: %w", method, err)
		}
		fields["media"] = string(raw)
	}
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			return fmt.Errorf("telegram %s: %w", method, err)
		}
	}
	for i, d := range docs {
		field := fmt.Sprintf("file%d", i)
		if method == "sendDocument" {
			field = "document"
		}
		fw, err := w.CreateFormFile(field, d.Name)
		if err != nil {
			return fmt.Errorf("telegram %s: %w", method, err)
		}
		if _, err := fw.Write(d.Data); err != nil {
			return fmt.Errorf("telegram %s: %w", method, err)
		}
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("telegram %s: %w", method, err)
	}
	_, err := t.post(ctx, method, w.FormDataContentType(), &buf)
	return err
}

// post sends a ready body (multipart uploads); answers as in call.
func (t *Telegram) post(ctx context.Context, method, contentType string, body io.Reader) (json.RawMessage, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.APIURL+"/bot"+t.Token+"/"+method, body)
	if err != nil {
		return nil, fmt.Errorf("telegram %s: bad api url", method)
	}
	req.Header.Set("Content-Type", contentType)
	return t.do(req, method)
}

// cutTo keeps the first n characters of s.
func cutTo(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
