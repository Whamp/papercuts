package papercuts

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var legacyEntryHeading = regexp.MustCompile(`^## (\S+) — (\S+)\s*$`)

// ParseLegacyMarkdown reads a PAPERCUTS.md log written by papercuts v0.1.0 and
// returns its entries as captures. Each ID is derived from the original
// timestamp and text, so the result is the same on every call.
func ParseLegacyMarkdown(reader io.Reader) ([]Capture, error) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)

	var captures []Capture
	var current *Capture
	var body []string
	finish := func() error {
		if current == nil {
			return nil
		}
		capture, err := NewCapture(current.At, strings.Join(body, "\n"))
		if err != nil {
			return fmt.Errorf("legacy entry %s: %w", current.At.Format(time.RFC3339Nano), err)
		}
		capture.Severity, capture.Reporter, capture.Model = current.Severity, current.Reporter, current.Model
		captures = append(captures, capture)
		current, body = nil, nil
		return nil
	}
	for scanner.Scan() {
		line := scanner.Text()
		if match := legacyEntryHeading.FindStringSubmatch(line); match != nil {
			at, err := time.Parse(time.RFC3339Nano, match[1])
			if err == nil {
				if err := finish(); err != nil {
					return nil, err
				}
				current = &Capture{At: at, Severity: match[2]}
				continue
			}
		}
		if current == nil {
			continue
		}
		switch {
		case line == ">":
			body = append(body, "")
		case strings.HasPrefix(line, "> "):
			body = append(body, strings.TrimPrefix(line, "> "))
		case strings.HasPrefix(line, "- Reporter: "):
			current.Reporter = unquoteLegacyLabel(strings.TrimPrefix(line, "- Reporter: "))
		case strings.HasPrefix(line, "- Model: "):
			current.Model = unquoteLegacyLabel(strings.TrimPrefix(line, "- Model: "))
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read legacy log: %w", err)
	}
	if err := finish(); err != nil {
		return nil, err
	}
	return captures, nil
}

func unquoteLegacyLabel(value string) string {
	if unquoted, err := strconv.Unquote(value); err == nil {
		return unquoted
	}
	return value
}
