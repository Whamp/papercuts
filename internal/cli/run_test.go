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
		{name: "flags after quoted text", args: []string{"capture", "old habit, flags last", "--severity", "high", "--global"}, wantText: "old habit, flags last", want: papercuts.Capture{Severity: "high"}},
		{name: "unquoted sentence that contains --help", args: []string{"tool", "crashed", "on", "--help", "flag"}, wantText: "tool crashed on --help flag"},
		{name: "unquoted sentence that contains a dash and an old flag", args: []string{"range", "was", "1", "-", "5", "with", "--global-path", "/tmp/x"}, stdin: "not read", wantText: "range was 1 - 5 with --global-path /tmp/x"},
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
		{name: "split together with group", args: []string{"triage", "abc", "--split", "--group", "def"}, wantCode: 2, wantStderr: "--split"},
		{name: "queue with a bad count", args: []string{"queue", "-n", "0"}, wantCode: 2, wantStderr: "-n <count>"},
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

func TestTriageLoopGroupsRanksAndFlagsFrictionThatCameBack(t *testing.T) {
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
	if !strings.HasPrefix(queue, " 1. "+skills) || !strings.Contains(queue, "CAME BACK") || !strings.Contains(queue, "x2") {
		t.Errorf("queue after the friction came back = %q, want the skills group that came back first with 2 captures", queue)
	}
	show := s.mustRun("show", again)
	for _, want := range []string{"group: " + skills + " (2 captures)", "status: CAME BACK", "was: fixed on 2026-12-01", "ref: https://example.invalid/pr/1", "same group: " + skills} {
		if !strings.Contains(show, want) {
			t.Errorf("show = %q, want it to contain %q", show, want)
		}
	}
	if got := s.mustRun("list", "--all"); strings.Count(got, "\n") != 3 {
		t.Errorf("list --all = %q, want three groups", got)
	}

	if got := s.mustRun("triage", again, "clarify", "--split", "--note", "say so in the skill"); !strings.Contains(got, "split from its group") {
		t.Errorf("triage --split = %q, want confirmation of the split", got)
	}
	queue = s.mustRun("queue")
	if strings.Contains(queue, "CAME BACK") || !strings.Contains(queue, again+"  clarify") || strings.Count(s.mustRun("list", "--all"), "\n") != 4 {
		t.Errorf("queue after the split = %q, want the split capture as its own clarify group and the skills group closed again", queue)
	}
}

func TestQueueLimitAndAmbiguousIDPrefix(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	// Capture until two IDs share their first digit; 17 captures guarantee it.
	shared := ""
	for index := 0; shared == "" && index < 17; index++ {
		s.mustRun("capture", "tool "+strings.Repeat("x", index+1)+" failed")
		first := map[byte]bool{}
		for _, capture := range s.captures() {
			if first[capture.ID[0]] {
				shared = capture.ID[:1]
			}
			first[capture.ID[0]] = true
		}
	}
	if _, stderr, code := s.run("", "show", shared); code != 2 || !strings.Contains(stderr, "use more digits") {
		t.Errorf("show %q = code %d, stderr %q; want code 2 and a request for more digits", shared, code, stderr)
	}
	captures := s.captures()
	for _, capture := range captures {
		s.mustRun("triage", capture.ID, "fix")
	}
	got := s.mustRun("queue", "-n", "1")
	if strings.Count(got, "\n") != 2 || !strings.Contains(got, "more groups are not shown") {
		t.Errorf("queue -n 1 with %d groups = %q; want one group and a count of the hidden groups", len(captures), got)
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

func TestImportMergesTheCaptureLogOfAnotherMachine(t *testing.T) {
	t.Parallel()
	other := newSandbox(t)
	other.mustRun("gargantua: first report from another machine")
	other.mustRun("gargantua: second report from another machine")
	otherLog := filepath.Join(other.env["PAPERCUTS_DIR"], "captures.jsonl")

	s := newSandbox(t)
	s.mustRun("desktop: a report that is already in this store")
	if got := s.mustRun("import", otherLog); !strings.Contains(got, "Imported 2 captures") {
		t.Errorf("first import = %q, want 2 imported", got)
	}
	if got := s.mustRun("import", otherLog); !strings.Contains(got, "Imported 0 captures") || !strings.Contains(got, "2 were already present") {
		t.Errorf("second import = %q, want 0 imported and 2 already present", got)
	}
	got, want := s.captures(), other.captures()
	if len(got) != 3 || got[1] != want[0] || got[2] != want[1] {
		t.Errorf("store after two imports = %+v, want its own capture and then %+v unchanged", got, want)
	}
}

func TestImportRejectsAFileThatIsNotACaptureLog(t *testing.T) {
	t.Parallel()
	const capture = `{"id":"0a1b2c3d","at":"2026-12-01T00:00:00Z","text":"a real capture"}`
	tests := []struct {
		name, content, wantStderr string
	}{
		{name: "triage log", content: `{"at":"2026-12-01T00:00:00Z","id":"0a1b2c3d","disposition":"fix"}`, wantStderr: "record 1 is not a capture"},
		{name: "Markdown under a jsonl name", content: "# PAPERCUTS\n", wantStderr: "line 1"},
		{name: "bad record after a good one", content: capture + "\n{}\n", wantStderr: "record 2 is not a capture"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			s := newSandbox(t)
			path := filepath.Join(t.TempDir(), "captures.jsonl")
			if err := os.WriteFile(path, []byte(test.content), 0o600); err != nil {
				t.Fatal(err)
			}
			_, stderr, code := s.run("", "import", path)
			if code != 1 || !strings.Contains(stderr, test.wantStderr) {
				t.Errorf("import exited %d with %q, want exit 1 and %q", code, stderr, test.wantStderr)
			}
			if got := s.captures(); len(got) != 0 {
				t.Errorf("store after a rejected import = %+v, want no captures", got)
			}
		})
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
	f.Add("capture\x00--severity\x00low\x00text")
	f.Add("--global\x00--stdin\x00-\x00--\x00--x")
	f.Add("--model")
	f.Add("two words\x00and\x00--help\nlater")
	f.Fuzz(func(t *testing.T, line string) {
		args := strings.Split(line, "\x00")
		parsed, err := parseCaptureArgs(args)
		// Once a description starts with two plain words, the parser must keep every later argument as text.
		if len(args) < 2 || strings.HasPrefix(args[0], "-") || strings.HasPrefix(args[1], "-") {
			return
		}
		if want := strings.Join(args, " "); err != nil || parsed.text != want || parsed.help || parsed.stdin {
			t.Errorf("parseCaptureArgs(%q) = %+v, %v; want only the text %q", args, parsed, err, want)
		}
	})
}
