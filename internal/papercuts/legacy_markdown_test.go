package papercuts

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParseLegacyMarkdownReadsV010Log(t *testing.T) {
	t.Parallel()
	file, err := os.Open("../../testdata/legacy-v0.1.0-log.md")
	if err != nil {
		t.Fatalf("os.Open() returned error: %v", err)
	}
	defer func() {
		if err := file.Close(); err != nil {
			t.Errorf("Close() returned error: %v", err)
		}
	}()
	got, err := ParseLegacyMarkdown(file)
	if err != nil {
		t.Fatalf("ParseLegacyMarkdown() returned error: %v", err)
	}
	multiline := "First line of a multiline entry.\n\n## 2026-01-01T00:00:00Z — low is quoted text, not a heading."
	third, err := NewCapture(time.Date(2026, 8, 1, 10, 0, 0, 0, time.UTC), multiline)
	if err != nil {
		t.Fatalf("NewCapture() returned error: %v", err)
	}
	third.Severity, third.Reporter = "medium", `Research "Ops" INV19`
	// The first two IDs come from: printf '<timestamp>\n<text>' | sha256sum | cut -c1-8
	want := []Capture{
		{ID: "7fe5311e", At: time.Date(2026, 7, 11, 2, 20, 18, 155796858, time.UTC), Text: "The formatter required an undocumented working directory.", Severity: "low"},
		{ID: "388d70b4", At: time.Date(2026, 7, 16, 16, 54, 14, 258151491, time.UTC), Text: "The commit helper included 15 unrelated files.", Severity: "high", Reporter: "pi", Model: "gpt-5.6-sol"},
		third,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseLegacyMarkdown() =\n%+v\nwant\n%+v", got, want)
	}
}

func FuzzParseLegacyMarkdown(f *testing.F) {
	f.Add("## 2026-07-11T02:20:18Z — low\n\n> text\n")
	f.Add("## 2026-07-11T02:20:18Z — high\n\n- Reporter: \"pi\n\n>\n> x\n## not-a-time — low\n> y")
	f.Fuzz(func(t *testing.T, log string) {
		captures, err := ParseLegacyMarkdown(strings.NewReader(log))
		if err != nil {
			return
		}
		for _, capture := range captures {
			if len(capture.ID) != 8 || strings.TrimSpace(capture.Text) == "" {
				t.Errorf("ParseLegacyMarkdown(%q) returned an incomplete capture %+v", log, capture)
			}
		}
	})
}
