package papercuts

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func mustCapture(t *testing.T, at time.Time, text string) Capture {
	t.Helper()
	capture, err := NewCapture(at, text)
	if err != nil {
		t.Fatalf("NewCapture(%v, %q) returned error: %v", at, text, err)
	}
	return capture
}

func TestStoreRoundTripsCapturesWithoutInit(t *testing.T) {
	t.Parallel()
	store := Store{Dir: filepath.Join(t.TempDir(), "not", "created", "yet")}
	if got, err := store.Captures(); err != nil || got != nil {
		t.Fatalf("Captures() on a missing store = %v, %v; want nil, nil", got, err)
	}
	first := mustCapture(t, time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC), "lane: merge removed my working directory")
	first.Dir, first.Runtime, first.Session = "/work/app", "codex", "thread-1"
	second := mustCapture(t, time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC), "two\nlines \"quoted\"")
	for _, capture := range []Capture{first, second} {
		if err := store.AppendCapture(capture); err != nil {
			t.Fatalf("AppendCapture(%s) returned error: %v", capture.ID, err)
		}
	}
	got, err := store.Captures()
	if err != nil {
		t.Fatalf("Captures() returned error: %v", err)
	}
	if want := []Capture{first, second}; !reflect.DeepEqual(got, want) {
		t.Errorf("Captures() = %+v, want %+v", got, want)
	}
}

func TestStoreCreatesPrivateFiles(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permission bits do not apply on Windows")
	}
	store := Store{Dir: filepath.Join(t.TempDir(), "store")}
	if err := store.AppendCapture(mustCapture(t, time.Unix(1, 0), "private")); err != nil {
		t.Fatalf("AppendCapture() returned error: %v", err)
	}
	for path, want := range map[string]os.FileMode{store.Dir: 0o700, filepath.Join(store.Dir, "captures.jsonl"): 0o600} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("os.Stat(%s) returned error: %v", path, err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("mode of %s = %o, want %o", path, got, want)
		}
	}
}

func TestStoreReportsMalformedLineNumber(t *testing.T) {
	t.Parallel()
	store := Store{Dir: t.TempDir()}
	if err := store.AppendCapture(mustCapture(t, time.Unix(1, 0), "good")); err != nil {
		t.Fatalf("AppendCapture() returned error: %v", err)
	}
	path := filepath.Join(store.Dir, "captures.jsonl")
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatalf("os.OpenFile() returned error: %v", err)
	}
	if _, err := file.WriteString("{\"id\": truncated\n"); err != nil {
		t.Fatalf("WriteString() returned error: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("Close() returned error: %v", err)
	}
	_, err = store.Captures()
	if err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Errorf("Captures() error = %v, want an error that names line 2", err)
	}
}

func TestStoreKeepsConcurrentAppendsWhole(t *testing.T) {
	t.Parallel()
	store := Store{Dir: filepath.Join(t.TempDir(), "store")}
	const writers, perWriter = 24, 25
	var group sync.WaitGroup
	failures := make(chan error, writers*perWriter)
	for writer := range writers {
		group.Add(1)
		go func() {
			defer group.Done()
			for index := range perWriter {
				text := fmt.Sprintf("writer %d entry %d %s", writer, index, strings.Repeat("x", 2000))
				capture, err := NewCapture(time.Unix(int64(writer), int64(index)), text)
				if err == nil {
					err = store.AppendCapture(capture)
				}
				if err != nil {
					failures <- err
				}
			}
		}()
	}
	group.Wait()
	close(failures)
	for err := range failures {
		t.Errorf("concurrent AppendCapture() returned error: %v", err)
	}
	got, err := store.Captures()
	if err != nil {
		t.Fatalf("Captures() after concurrent appends returned error: %v", err)
	}
	ids := make(map[string]bool)
	for _, capture := range got {
		ids[capture.ID] = true
	}
	if len(got) != writers*perWriter || len(ids) != writers*perWriter {
		t.Errorf("Captures() returned %d records with %d distinct IDs, want %d of each", len(got), len(ids), writers*perWriter)
	}
}

func TestResolveStoreDir(t *testing.T) {
	t.Parallel()
	home := func() (string, error) { return filepath.Join(string(filepath.Separator), "home", "dev"), nil }
	// A temporary directory is absolute on every operating system; a path that
	// starts with a separator is not absolute on Windows.
	absolute := filepath.Join(t.TempDir(), "pc")
	tests := []struct {
		name, env, want string
		home            func() (string, error)
		wantErr         bool
	}{
		{name: "default is under home", home: home, want: filepath.Join(string(filepath.Separator), "home", "dev", ".papercuts")},
		{name: "environment overrides", env: absolute, home: home, want: absolute},
		{name: "relative override is rejected", env: "relative/dir", home: home, wantErr: true},
		{name: "home failure is reported", home: func() (string, error) { return "", errors.New("no home") }, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			lookup := func(string) (string, bool) { return test.env, test.env != "" }
			got, err := ResolveStoreDir(lookup, test.home)
			if (err != nil) != test.wantErr || got != test.want {
				t.Errorf("ResolveStoreDir(env %q) = %q, %v; want %q, error %t", test.env, got, err, test.want, test.wantErr)
			}
		})
	}
}
