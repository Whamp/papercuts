package papercuts

import "testing"

func TestDetectAgentRuntime(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		env  map[string]string
		want DetectedRuntime
	}{
		{name: "no agent", env: map[string]string{"TERM": "xterm"}, want: DetectedRuntime{}},
		{name: "pi exposes session and model", env: map[string]string{"PI_CODING_AGENT": "1", "PI_SESSION_ID": "s-1", "PI_MODEL": "glm-5.4"}, want: DetectedRuntime{Runtime: "pi", Session: "s-1", Model: "glm-5.4"}},
		{name: "codex thread is the session", env: map[string]string{"CODEX_THREAD_ID": "t-9"}, want: DetectedRuntime{Runtime: "codex", Session: "t-9"}},
		{name: "claude code", env: map[string]string{"CLAUDECODE": "1", "CLAUDE_CODE_SESSION_ID": "c-3"}, want: DetectedRuntime{Runtime: "claude-code", Session: "c-3"}},
		{name: "empty marker does not count", env: map[string]string{"CLAUDECODE": ""}, want: DetectedRuntime{}},
		{name: "a runtime started from Claude Code wins", env: map[string]string{"CLAUDECODE": "1", "CODEX_THREAD_ID": "t-2"}, want: DetectedRuntime{Runtime: "codex", Session: "t-2"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			lookup := func(key string) (string, bool) { value, ok := test.env[key]; return value, ok }
			if got := DetectAgentRuntime(lookup); got != test.want {
				t.Errorf("DetectAgentRuntime(%v) = %+v, want %+v", test.env, got, test.want)
			}
		})
	}
}
