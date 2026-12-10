package papercuts

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	captureLogName = "captures.jsonl"
	triageLogName  = "triage.jsonl"
)

// Store is the directory that holds the append-only capture log
// (captures.jsonl) and triage log (triage.jsonl). The directory and the files
// are created on first use; there is no init step.
type Store struct {
	Dir string
}

// ResolveStoreDir returns $PAPERCUTS_DIR when it is set, otherwise ~/.papercuts.
func ResolveStoreDir(lookupEnv func(string) (string, bool), userHomeDir func() (string, error)) (string, error) {
	if dir, ok := lookupEnv("PAPERCUTS_DIR"); ok && dir != "" {
		if !filepath.IsAbs(dir) {
			return "", fmt.Errorf("PAPERCUTS_DIR must be an absolute path: %q", dir)
		}
		return filepath.Clean(dir), nil
	}
	home, err := userHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home: %w", err)
	}
	return filepath.Join(home, ".papercuts"), nil
}

// AppendCapture adds one capture to the capture log.
func (s Store) AppendCapture(capture Capture) error {
	return appendJSONLine(filepath.Join(s.Dir, captureLogName), capture)
}

// Captures returns every capture in the order it was appended.
func (s Store) Captures() ([]Capture, error) {
	return readJSONLines[Capture](filepath.Join(s.Dir, captureLogName))
}

// AppendTriage adds one triage event to the triage log.
func (s Store) AppendTriage(event TriageEvent) error {
	return appendJSONLine(filepath.Join(s.Dir, triageLogName), event)
}

// TriageEvents returns every triage event in the order it was appended.
func (s Store) TriageEvents() ([]TriageEvent, error) {
	return readJSONLines[TriageEvent](filepath.Join(s.Dir, triageLogName))
}

func appendJSONLine(path string, record any) error {
	line, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("encode record: %w", err)
	}
	line = append(line, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create store directory: %w", err)
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open log: %w", err)
	}
	// One write call on an O_APPEND file keeps records from concurrent
	// processes whole on local filesystems, so no lock file is needed.
	if _, err := file.Write(line); err != nil {
		return errors.Join(fmt.Errorf("append to %s: %w", path, err), file.Close())
	}
	if err := file.Sync(); err != nil {
		return errors.Join(fmt.Errorf("sync %s: %w", path, err), file.Close())
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

// ParseCaptureLog reads the capture log of another store, for example
// captures.jsonl from another machine. It rejects a line that is not a capture,
// so that a wrong file does not add empty records.
func ParseCaptureLog(reader io.Reader) ([]Capture, error) {
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("read capture log: %w", err)
	}
	captures, err := decodeJSONLines[Capture](data, "capture log")
	if err != nil {
		return nil, err
	}
	for index, capture := range captures {
		if capture.ID == "" || capture.Text == "" || capture.At.IsZero() {
			return nil, fmt.Errorf("record %d is not a capture: it needs id, at and text", index+1)
		}
	}
	return captures, nil
}

func readJSONLines[T any](path string) ([]T, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read log: %w", err)
	}
	return decodeJSONLines[T](data, path)
}

func decodeJSONLines[T any](data []byte, name string) ([]T, error) {
	var records []T
	for index, line := range bytes.Split(data, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var record T
		if err := json.Unmarshal(line, &record); err != nil {
			return nil, fmt.Errorf("%s line %d: %w", name, index+1, err)
		}
		records = append(records, record)
	}
	return records, nil
}
