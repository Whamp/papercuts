package papercuts

import (
	"errors"
	"testing"
	"time"
)

func TestNewCaptureDerivesIDFromTimestampAndText(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 7, 11, 2, 20, 18, 155796858, time.UTC)
	const text = "The formatter required an undocumented working directory."

	got, err := NewCapture(at, text)
	if err != nil {
		t.Fatalf("NewCapture(%v, %q) returned error: %v", at, text, err)
	}
	// Independent oracle: printf '2026-07-11T02:20:18.155796858Z\n<text>' | sha256sum | cut -c1-8
	if want := "7fe5311e"; got.ID != want {
		t.Errorf("NewCapture(%v, %q).ID = %q, want %q", at, text, got.ID, want)
	}
	sameInstantOtherZone, err := NewCapture(at.In(time.FixedZone("PST", -8*3600)), text)
	if err != nil {
		t.Fatalf("NewCapture(other zone) returned error: %v", err)
	}
	if sameInstantOtherZone.ID != got.ID {
		t.Errorf("NewCapture(same instant, other zone).ID = %q, want %q", sameInstantOtherZone.ID, got.ID)
	}
	other, err := NewCapture(at, text+" Again.")
	if err != nil {
		t.Fatalf("NewCapture(other text) returned error: %v", err)
	}
	if other.ID == got.ID {
		t.Errorf("NewCapture(other text).ID = %q, want an ID that differs from %q", other.ID, got.ID)
	}
}

func TestNewCaptureNormalizesText(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, text, want string
		wantErr          error
	}{
		{name: "trims and unifies line endings", text: "  first\r\nsecond\rthird \n", want: "first\nsecond\nthird"},
		{name: "empty", text: "", wantErr: ErrEmptyCaptureText},
		{name: "whitespace only", text: " \r\n\t", wantErr: ErrEmptyCaptureText},
		{name: "invalid UTF-8", text: "bad \xff byte", wantErr: ErrInvalidCaptureText},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, err := NewCapture(time.Unix(0, 0), test.text)
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("NewCapture(%q) error = %v, want %v", test.text, err, test.wantErr)
			}
			if got.Text != test.want {
				t.Errorf("NewCapture(%q).Text = %q, want %q", test.text, got.Text, test.want)
			}
		})
	}
}

func TestCaptureSummaryCutsFirstLine(t *testing.T) {
	t.Parallel()
	capture := Capture{Text: "héllo wörld\nsecond line"}
	if got, want := capture.Summary(40), "héllo wörld"; got != want {
		t.Errorf("Summary(40) = %q, want %q", got, want)
	}
	if got, want := capture.Summary(6), "héllo…"; got != want {
		t.Errorf("Summary(6) = %q, want %q", got, want)
	}
}
