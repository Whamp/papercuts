// Package papercuts records agent workflow friction and tracks its triage.
package papercuts

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// ErrEmptyCaptureText reports capture text that is empty after trimming.
var ErrEmptyCaptureText = errors.New("capture text is empty")

// ErrInvalidCaptureText reports capture text that is not valid UTF-8.
var ErrInvalidCaptureText = errors.New("capture text is not valid UTF-8")

// Capture is one recorded papercut: a concrete instance of workflow friction
// that an agent met while it did other work.
type Capture struct {
	// ID is the first 8 hex digits of SHA-256 over the UTC timestamp and text.
	ID   string    `json:"id"`
	At   time.Time `json:"at"`
	Text string    `json:"text"`
	// Dir is the working directory of the command that made the capture.
	Dir  string `json:"dir,omitempty"`
	Host string `json:"host,omitempty"`
	// Runtime and Session are detected from the environment, not supplied by the caller.
	Runtime string `json:"runtime,omitempty"`
	Session string `json:"session,omitempty"`
	Model   string `json:"model,omitempty"`
	// Severity and Reporter are kept only when a caller still passes the v0.1.0 flags.
	Severity string `json:"severity,omitempty"`
	Reporter string `json:"reporter,omitempty"`
}

// NewCapture validates text and derives the stable capture ID. The same
// timestamp and text always give the same ID, so a repeated import of an old
// log does not create duplicates.
func NewCapture(at time.Time, text string) (Capture, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r", "\n"))
	if text == "" {
		return Capture{}, ErrEmptyCaptureText
	}
	if !utf8.ValidString(text) {
		return Capture{}, ErrInvalidCaptureText
	}
	at = at.UTC()
	sum := sha256.Sum256([]byte(at.Format(time.RFC3339Nano) + "\n" + text))
	return Capture{ID: hex.EncodeToString(sum[:4]), At: at, Text: text}, nil
}

// Summary returns the first line of the capture text, cut to at most limit runes.
func (c Capture) Summary(limit int) string {
	line, _, _ := strings.Cut(c.Text, "\n")
	runes := []rune(line)
	if len(runes) <= limit {
		return line
	}
	return string(runes[:limit-1]) + "…"
}
