package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Whamp/papercuts/internal/buildinfo"
	"github.com/Whamp/papercuts/internal/papercuts"
)

// sandbox runs commands against a store directory that does not exist yet,
// with a clock that advances one hour per reading.
type sandbox struct {
	t     *testing.T
	env   map[string]string
	clock time.Time
}

func newSandbox(t *testing.T) *sandbox {
	t.Helper()
	return &sandbox{t: t, env: map[string]string{"PAPERCUTS_DIR": filepath.Join(t.TempDir(), "fresh", "store")}, clock: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}
}

func (s *sandbox) run(stdin string, args ...string) (stdout, stderr string, code int) {
	s.t.Helper()
	var out, errOut bytes.Buffer
	system := System{
		Now:         func() time.Time { s.clock = s.clock.Add(time.Hour); return s.clock },
		LookupEnv:   func(key string) (string, bool) { value, ok := s.env[key]; return value, ok },
		UserHomeDir: func() (string, error) { return "/home/dev", nil },
		Getwd:       func() (string, error) { return "/work/any/directory", nil },
		Hostname:    func() (string, error) { return "testhost", nil },
	}
	code = Run(args, IO{Stdin: strings.NewReader(stdin), Stdout: &out, Stderr: &errOut}, system, buildinfo.Info{Version: "v0.2.0"})
	return out.String(), errOut.String(), code
}

func (s *sandbox) captures() []papercuts.Capture {
	s.t.Helper()
	captures, err := papercuts.Store{Dir: s.env["PAPERCUTS_DIR"]}.Captures()
	if err != nil {
		s.t.Fatalf("Captures() returned error: %v", err)
	}
	return captures
}

func (s *sandbox) mustRun(args ...string) string {
	s.t.Helper()
	stdout, stderr, code := s.run("", args...)
	if code != 0 {
		s.t.Fatalf("papercuts %q exited %d: %s", args, code, stderr)
	}
	return stdout
}

func TestFirstCaptureCommandSucceedsWithoutSetup(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, stdin, wantText string
		args                  []string
		want                  papercuts.Capture
	}{
		{name: "bare quoted text", args: []string{"lane: 'lane merge' deleted my cwd. Check: lane merge"}, wantText: "lane: 'lane merge' deleted my cwd. Check: lane merge"},
		{name: "bare unquoted words", args: []string{"formatter", "needs", "an", "undocumented", "cwd"}, wantText: "formatter needs an undocumented cwd"},
		{name: "v0.1.0 global form", args: []string{"capture", "--global", "--severity", "medium", "--reporter", "pi", "--model", "gpt-6.2-sol", "old habit"}, wantText: "old habit", want: papercuts.Capture{Severity: "medium", Reporter: "pi", Model: "gpt-6.2-sol"}},
		{name: "v0.1.0 project form with equals", args: []string{"capture", "--project", "--severity=low", "x"}, wantText: "x", want: papercuts.Capture{Severity: "low"}},
		{name: "v0.1.0 stdin form", args: []string{"capture", "--severity", "high", "--stdin"}, stdin: "line one\nline two\n", wantText: "line one\nline two", want: papercuts.Capture{Severity: "high"}},
		{name: "dash reads stdin", args: []string{"capture", "-"}, stdin: "from a pipe", wantText: "from a pipe"},
		{name: "flags before bare text", args: []string{"--severity", "low", "bare text after a flag"}, wantText: "bare text after a flag", want: papercuts.Capture{Severity: "low"}},
		{name: "text after double dash", args: []string{"capture", "--", "--help is the text"}, wantText: "--help is the text"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			s := newSandbox(t)
			s.env["CODEX_THREAD_ID"] = "thread-7"
			stdout, stderr, code := s.run(test.stdin, test.args...)
			if code != 0 {
				t.Fatalf("papercuts %q exited %d, stderr %q; want 0", test.args, code, stderr)
			}
			got := s.captures()
			if len(got) != 1 {
				t.Fatalf("store holds %d captures after papercuts %q, want 1", len(got), test.args)
			}
			if !strings.Contains(stdout, "Captured "+got[0].ID) {
				t.Errorf("stdout = %q, want it to confirm capture %s", stdout, got[0].ID)
			}
			test.want.ID, test.want.At, test.want.Text = got[0].ID, got[0].At, test.wantText
			test.want.Dir, test.want.Host, test.want.Runtime, test.want.Session = "/work/any/directory", "testhost", "codex", "thread-7"
			if test.want.Model == "" {
				test.want.Model = got[0].Model
			}
			if got[0] != test.want {
				t.Errorf("capture = %+v, want %+v", got[0], test.want)
			}
		})
	}
}

func TestInitFromOldHabitSucceedsAndWritesNothing(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	stdout, stderr, code := s.run("", "init", "--project", "--no-agents")
	if code != 0 || !strings.Contains(stdout, "No setup is needed") || stderr != "" {
		t.Errorf("papercuts init = code %d, stdout %q, stderr %q; want code 0 and a note that no setup is needed", code, stdout, stderr)
	}
	if got := s.captures(); len(got) != 0 {
		t.Errorf("store holds %d captures after init, want 0", len(got))
	}
}

func TestInvalidCommandsFailWithoutWriting(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, wantStderr string
		args             []string
		wantCode         int
	}{
		{name: "mistyped command", args: []string{"status"}, wantCode: 2, wantStderr: "to record friction run: papercuts"},
		{name: "empty text", args: []string{"capture", "  "}, wantCode: 2, wantStderr: "capture text is empty"},
		{name: "unknown capture option", args: []string{"capture", "--tag", "x", "some text"}, wantCode: 2, wantStderr: "unknown option"},
		{name: "missing flag value", args: []string{"capture", "text", "--severity"}, wantCode: 2, wantStderr: "requires a value"},
		{name: "unknown disposition", args: []string{"triage", "abc", "wontfix"}, wantCode: 2, wantStderr: "no capture has an ID"},
		{name: "show without ID", args: []string{"show"}, wantCode: 2, wantStderr: "one capture ID"},
		{name: "import of missing file", args: []string{"import", "/does/not/exist.md"}, wantCode: 1, wantStderr: "import"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			s := newSandbox(t)
			stdout, stderr, code := s.run("", test.args...)
			if code != test.wantCode || !strings.Contains(stderr, test.wantStderr) || stdout != "" {
				t.Errorf("papercuts %q = code %d, stdout %q, stderr %q; want code %d and stderr containing %q", test.args, code, stdout, stderr, test.wantCode, test.wantStderr)
			}
			if got := s.captures(); len(got) != 0 {
				t.Errorf("store holds %d captures after a failed command, want 0", len(got))
			}
		})
	}
}

func TestTriageLoopGroupsRanksAndFlagsRegressions(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.mustRun("skills: 'skills update --help' ran the update")
	s.mustRun("lane: 'lane merge' deleted my cwd")
	s.mustRun("my own typo in a path")
	captures := s.captures()
	skills, lane, typo := captures[0].ID, captures[1].ID, captures[2].ID

	if got := s.mustRun("list"); strings.Count(got, "\n") != 3 || !strings.Contains(got, "new") {
		t.Fatalf("list before triage = %q, want three new groups", got)
	}
	s.mustRun("triage", typo, "noise")
	s.mustRun("triage", lane, "fix", "--priority", "1", "--note", "refuse to delete cwd")
	s.mustRun("triage", skills[:5], "fixed", "--ref", "https://example.invalid/pr/1")
	if got := s.mustRun("queue"); !strings.HasPrefix(got, " 1. "+lane) || strings.Contains(got, skills) || !strings.Contains(got, "note: refuse to delete cwd") {
		t.Errorf("queue = %q, want only the lane group with its note", got)
	}
	if got := s.mustRun("list"); strings.Contains(got, typo) || strings.Contains(got, skills) {
		t.Errorf("list = %q, want noise and fixed groups hidden", got)
	}

	s.mustRun("skills: update --help ran the update again")
	again := s.captures()[3].ID
	if got := s.mustRun("triage", again, "--group", skills); !strings.Contains(got, "grouped under "+skills) {
		t.Errorf("triage --group = %q, want confirmation of the group", got)
	}
	queue := s.mustRun("queue")
	if !strings.HasPrefix(queue, " 1. "+skills) || !strings.Contains(queue, "REGRESSED") || !strings.Contains(queue, "x2") {
		t.Errorf("queue after the friction came back = %q, want the regressed skills group first with 2 captures", queue)
	}
	show := s.mustRun("show", again)
	for _, want := range []string{"group: " + skills + " (2 captures)", "status: REGRESSED", "ref: https://example.invalid/pr/1", "same group: " + skills} {
		if !strings.Contains(show, want) {
			t.Errorf("show = %q, want it to contain %q", show, want)
		}
	}
	if got := s.mustRun("list", "--all"); strings.Count(got, "\n") != 3 {
		t.Errorf("list --all = %q, want three groups", got)
	}
}

func TestImportOfLegacyLogIsRepeatable(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	const legacy = "../../testdata/legacy-v0.1.0-log.md"
	if got := s.mustRun("import", legacy); !strings.Contains(got, "Imported 3 captures") {
		t.Errorf("first import = %q, want 3 imported", got)
	}
	if got := s.mustRun("import", legacy); !strings.Contains(got, "Imported 0 captures") || !strings.Contains(got, "3 were already present") {
		t.Errorf("second import = %q, want 0 imported and 3 already present", got)
	}
	if got := s.captures(); len(got) != 3 || got[1].Reporter != "pi" {
		t.Errorf("store after two imports = %+v, want the 3 legacy captures once", got)
	}
}

func TestGuidanceRowStaysShort(t *testing.T) {
	t.Parallel()
	if got := len(strings.Fields(GuidanceRow)); got > 50 {
		t.Errorf("GuidanceRow has %d words, want at most 50", got)
	}
	s := newSandbox(t)
	if got := s.mustRun("guidance"); got != GuidanceRow+"\n" {
		t.Errorf("guidance = %q, want the guidance row", got)
	}
}

func TestReviewedHelpArtifact(t *testing.T) {
	t.Parallel()
	const path = "../../testdata/cli-help.txt"
	s := newSandbox(t)
	got := "$ papercuts --help\n" + s.mustRun("--help") + "\n$ papercuts guidance\n" + s.mustRun("guidance") + "\n$ papercuts version\n" + s.mustRun("version")
	if os.Getenv("PAPERCUTS_UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatalf("os.WriteFile() returned error: %v", err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("os.ReadFile() returned error: %v", err)
	}
	if got != string(want) {
		t.Errorf("reviewed help artifact changed; rerun with PAPERCUTS_UPDATE_GOLDEN=1 after review\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func FuzzParseCaptureArgs(f *testing.F) {
	f.Add("capture --severity low text")
	f.Add("--global --stdin - -- --x")
	f.Add("--model")
	f.Fuzz(func(t *testing.T, line string) {
		args := strings.Fields(line)
		parsed, err := parseCaptureArgs(args)
		if err != nil {
			return
		}
		if strings.Contains(parsed.text, "\n") {
			t.Errorf("parseCaptureArgs(%q).text = %q, want words joined by spaces", args, parsed.text)
		}
	})
}
