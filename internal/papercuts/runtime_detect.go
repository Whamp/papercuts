package papercuts

// runtimeMarkers lists the environment variables that each agent runtime sets
// for the commands it starts. The first marker that is present wins.
var runtimeMarkers = []struct {
	marker, runtime, sessionEnv, modelEnv string
}{
	{marker: "PI_CODING_AGENT", runtime: "pi", sessionEnv: "PI_SESSION_ID", modelEnv: "PI_MODEL"},
	{marker: "CODEX_THREAD_ID", runtime: "codex", sessionEnv: "CODEX_THREAD_ID"},
	{marker: "CLAUDECODE", runtime: "claude-code", sessionEnv: "CLAUDE_CODE_SESSION_ID"},
}

// DetectedRuntime is the attribution that DetectAgentRuntime reads from the
// environment. Fields that the runtime does not expose stay empty.
type DetectedRuntime struct {
	Runtime, Session, Model string
}

// DetectAgentRuntime names the agent runtime that started the papercuts
// command, with its session ID and model when the runtime exposes them. Real
// captures show that callers omit the model on 77% of captures and misstate
// it on a third of the rest, so attribution is detected instead of asked for.
func DetectAgentRuntime(lookupEnv func(string) (string, bool)) DetectedRuntime {
	for _, candidate := range runtimeMarkers {
		if value, ok := lookupEnv(candidate.marker); !ok || value == "" {
			continue
		}
		detected := DetectedRuntime{Runtime: candidate.runtime}
		if candidate.sessionEnv != "" {
			detected.Session, _ = lookupEnv(candidate.sessionEnv)
		}
		if candidate.modelEnv != "" {
			detected.Model, _ = lookupEnv(candidate.modelEnv)
		}
		return detected
	}
	return DetectedRuntime{}
}
