// Package cli implements the papercuts command-line interface.
package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Whamp/papercuts/internal/buildinfo"
	"github.com/Whamp/papercuts/internal/papercuts"
)

// minBareCaptureWords is the fewest words that make 'papercuts <text>' a
// capture. A shorter first argument is treated as a mistyped command.
const minBareCaptureWords = 3

// defaultQueueLength is the number of fix-queue groups that 'queue' shows.
const defaultQueueLength = 15

// IO contains the process streams.
type IO struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// System supplies the process facts that commands read, so that tests can replace them.
type System struct {
	Now         func() time.Time
	LookupEnv   func(string) (string, bool)
	UserHomeDir func() (string, error)
	Getwd       func() (string, error)
	Hostname    func() (string, error)
}

// OSSystem returns the System of the running process.
func OSSystem() System {
	return System{Now: time.Now, LookupEnv: os.LookupEnv, UserHomeDir: os.UserHomeDir, Getwd: os.Getwd, Hostname: os.Hostname}
}

type usageError struct{ message string }

func (e *usageError) Error() string { return e.message }

func usagef(format string, values ...any) error {
	return &usageError{message: fmt.Sprintf(format, values...)}
}

// Run executes one command and returns its process exit code: 0 for success,
// 2 for a usage error, 1 for any other failure.
func Run(args []string, streams IO, system System, build buildinfo.Info) int {
	output, err := dispatch(args, streams.Stdin, system, build)
	if err != nil {
		code := 1
		var usage *usageError
		if errors.As(err, &usage) {
			code = 2
		}
		if _, writeErr := fmt.Fprintf(streams.Stderr, "papercuts: %v\n", err); writeErr != nil {
			return 1
		}
		return code
	}
	if _, err := io.WriteString(streams.Stdout, output); err != nil {
		return 1
	}
	return 0
}

func dispatch(args []string, stdin io.Reader, system System, build buildinfo.Info) (string, error) {
	if len(args) == 0 {
		return helpText, nil
	}
	switch args[0] {
	case "-h", "--help", "help":
		return helpText, nil
	case "guidance":
		return GuidanceRow + "\n", nil
	case "version", "--version":
		return build.String() + "\n", nil
	case "init":
		// v0.1.0 needed this step before the first capture. Scripts and habits still run it.
		return "No setup is needed. Record friction with: papercuts \"<what failed and what you did instead>\"\n", nil
	case "capture":
		return runCapture(args[1:], stdin, system)
	case "list":
		return runList(args[1:], system)
	case "show":
		return runShow(args[1:], system)
	case "triage":
		return runTriage(args[1:], system)
	case "queue":
		return runQueue(args[1:], system)
	case "import":
		return runImport(args[1:], system)
	}
	if strings.HasPrefix(args[0], "-") || len(strings.Fields(strings.Join(args, " "))) >= minBareCaptureWords {
		return runCapture(args, stdin, system)
	}
	return "", usagef("unknown command %q; to record friction run: papercuts \"<what failed and what you did instead>\"; run 'papercuts --help' for all commands", args[0])
}

func openStore(system System) (papercuts.Store, error) {
	dir, err := papercuts.ResolveStoreDir(system.LookupEnv, system.UserHomeDir)
	if err != nil {
		return papercuts.Store{}, err
	}
	return papercuts.Store{Dir: dir}, nil
}

type captureArgs struct {
	text, severity, reporter, model string
	stdin, help                     bool
}

// parseCaptureArgs accepts the bare form and every v0.1.0 capture flag, so
// that a command written from old habit still records the friction. Options
// can stand before or after a quoted description. When the description is
// not quoted, everything after its second word is text, so that a sentence
// that contains '--help' or '-' is recorded and not interpreted.
func parseCaptureArgs(args []string) (captureArgs, error) {
	var parsed captureArgs
	var words []string
	for index := 0; index < len(args); index++ {
		argument := args[index]
		if len(words) >= 2 {
			words = append(words, args[index:]...)
			break
		}
		name, value, hasValue := strings.Cut(argument, "=")
		if !strings.HasPrefix(argument, "--") && argument != "-h" {
			if argument == "-" {
				parsed.stdin = true
				continue
			}
			words = append(words, argument)
			continue
		}
		switch name {
		case "--":
			words = append(words, args[index+1:]...)
			index = len(args)
		case "-h", "--help":
			parsed.help = true
		case "--stdin":
			parsed.stdin = true
		case "--global", "--project":
			// One store serves every directory; the v0.1.0 scope flags have no effect.
		case "--severity", "--reporter", "--model", "--global-path":
			if !hasValue {
				if index+1 >= len(args) {
					return parsed, usagef("%s requires a value", name)
				}
				index++
				value = args[index]
			}
			switch name {
			case "--severity":
				parsed.severity = value
			case "--reporter":
				parsed.reporter = value
			case "--model":
				parsed.model = value
			}
		default:
			return parsed, usagef("unknown option %q; put the whole description in one quoted argument", name)
		}
	}
	parsed.text = strings.Join(words, " ")
	return parsed, nil
}

func runCapture(args []string, stdin io.Reader, system System) (string, error) {
	parsed, err := parseCaptureArgs(args)
	if err != nil {
		return "", err
	}
	if parsed.help {
		return helpText, nil
	}
	if parsed.stdin {
		piped, err := io.ReadAll(stdin)
		if err != nil {
			return "", fmt.Errorf("read description from stdin: %w", err)
		}
		parsed.text = strings.TrimSpace(parsed.text + "\n" + string(piped))
	}
	capture, err := papercuts.NewCapture(system.Now(), parsed.text)
	if err != nil {
		return "", usagef("%v; describe what failed: papercuts \"<tool>: <exact command> -> <what went wrong>\"", err)
	}
	// The working directory and host name are context only; a capture is still worth keeping without them.
	capture.Dir, _ = system.Getwd()
	capture.Host, _ = system.Hostname()
	detected := papercuts.DetectAgentRuntime(system.LookupEnv)
	capture.Runtime, capture.Session, capture.Model = detected.Runtime, detected.Session, detected.Model
	if capture.Model == "" {
		capture.Model = parsed.model
	}
	capture.Severity, capture.Reporter = parsed.severity, parsed.reporter

	store, err := openStore(system)
	if err != nil {
		return "", err
	}
	if err := store.AppendCapture(capture); err != nil {
		return "", err
	}
	return fmt.Sprintf("Captured %s. Continue your task.\n", capture.ID), nil
}

func loadGroups(system System) ([]papercuts.Capture, []papercuts.CaptureGroup, error) {
	store, err := openStore(system)
	if err != nil {
		return nil, nil, err
	}
	captures, err := store.Captures()
	if err != nil {
		return nil, nil, err
	}
	events, err := store.TriageEvents()
	if err != nil {
		return nil, nil, err
	}
	return captures, papercuts.GroupCaptures(captures, events), nil
}

// groupStatus is the one-word state shown by list, show and queue.
func groupStatus(group papercuts.CaptureGroup) string {
	status := string(group.Disposition)
	if group.CameBack() {
		status = "CAME BACK"
	}
	if group.Priority != 0 {
		status += " P" + strconv.Itoa(group.Priority)
	}
	return status
}

// groupHead returns the capture that the group is named after.
func groupHead(group papercuts.CaptureGroup) papercuts.Capture {
	for _, capture := range group.Captures {
		if capture.ID == group.ID {
			return capture
		}
	}
	return group.Captures[0]
}

func runList(args []string, system System) (string, error) {
	all := false
	for _, argument := range args {
		if argument != "--all" {
			return "", usagef("list: unexpected argument %q; the only option is --all", argument)
		}
		all = true
	}
	_, groups, err := loadGroups(system)
	if err != nil {
		return "", err
	}
	var output strings.Builder
	for _, group := range groups {
		if !all && !group.NeedsAttention() {
			continue
		}
		fmt.Fprintf(&output, "%s  %s  x%d  %-12s %s\n", group.ID, group.LastSeen().Format(time.DateOnly), len(group.Captures), groupStatus(group), groupHead(group).Summary(110))
	}
	if output.Len() == 0 {
		return "No captures need attention.\n", nil
	}
	return output.String(), nil
}

func resolveCaptureID(captures []papercuts.Capture, prefix string) (string, error) {
	var matches []string
	for _, capture := range captures {
		if capture.ID == prefix {
			return capture.ID, nil
		}
		if strings.HasPrefix(capture.ID, prefix) {
			matches = append(matches, capture.ID)
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return "", usagef("no capture has an ID that starts with %q; run 'papercuts list --all'", prefix)
	default:
		return "", usagef("ID prefix %q matches %d captures; use more digits", prefix, len(matches))
	}
}

func runShow(args []string, system System) (string, error) {
	if len(args) != 1 {
		return "", usagef("show: give one capture ID")
	}
	captures, groups, err := loadGroups(system)
	if err != nil {
		return "", err
	}
	id, err := resolveCaptureID(captures, args[0])
	if err != nil {
		return "", err
	}
	var output strings.Builder
	for _, group := range groups {
		for _, capture := range group.Captures {
			if capture.ID != id {
				continue
			}
			fmt.Fprintf(&output, "id: %s\nat: %s\n", capture.ID, capture.At.Format(time.RFC3339))
			for _, field := range [][2]string{{"runtime", capture.Runtime}, {"model", capture.Model}, {"session", capture.Session}, {"host", capture.Host}, {"dir", capture.Dir}, {"severity", capture.Severity}, {"reporter", capture.Reporter}} {
				if field[1] != "" {
					fmt.Fprintf(&output, "%s: %s\n", field[0], field[1])
				}
			}
			fmt.Fprintf(&output, "group: %s (%d captures)\nstatus: %s\n", group.ID, len(group.Captures), groupStatus(group))
			if group.CameBack() {
				fmt.Fprintf(&output, "was: %s on %s\n", group.Disposition, group.DecidedAt.Format(time.DateOnly))
			}
			for _, field := range [][2]string{{"note", group.Note}, {"ref", group.Ref}} {
				if field[1] != "" {
					fmt.Fprintf(&output, "%s: %s\n", field[0], field[1])
				}
			}
			fmt.Fprintf(&output, "\n%s\n", capture.Text)
			for _, other := range group.Captures {
				if other.ID != id {
					fmt.Fprintf(&output, "\nsame group: %s  %s  %s", other.ID, other.At.Format(time.DateOnly), other.Summary(90))
				}
			}
			if len(group.Captures) > 1 {
				output.WriteString("\n")
			}
		}
	}
	return output.String(), nil
}

func runTriage(args []string, system System) (string, error) {
	event := papercuts.TriageEvent{At: system.Now().UTC()}
	var positional []string
	for index := 0; index < len(args); index++ {
		argument := args[index]
		if !strings.HasPrefix(argument, "--") {
			positional = append(positional, argument)
			continue
		}
		if argument == "--split" {
			event.Split = true
			continue
		}
		if index+1 >= len(args) {
			return "", usagef("triage: %s requires a value", argument)
		}
		index++
		value := args[index]
		switch argument {
		case "--group":
			event.Group = value
		case "--note":
			event.Note = value
		case "--ref":
			event.Ref = value
		case "--priority":
			priority, err := strconv.Atoi(value)
			if err != nil || priority < 1 || priority > 3 {
				return "", usagef("triage: --priority must be 1, 2 or 3, not %q", value)
			}
			event.Priority = priority
		default:
			return "", usagef("triage: unknown option %q", argument)
		}
	}
	if len(positional) == 0 || len(positional) > 2 || (len(positional) == 1 && event.Group == "" && !event.Split) || (event.Split && event.Group != "") {
		return "", usagef("triage: use 'papercuts triage <id> <disposition>', 'papercuts triage <id> --group <id>' or 'papercuts triage <id> --split'")
	}
	store, err := openStore(system)
	if err != nil {
		return "", err
	}
	captures, err := store.Captures()
	if err != nil {
		return "", err
	}
	if event.ID, err = resolveCaptureID(captures, positional[0]); err != nil {
		return "", err
	}
	result := "Triaged " + event.ID + ":"
	if event.Group != "" {
		if event.Group, err = resolveCaptureID(captures, event.Group); err != nil {
			return "", err
		}
		result += " grouped under " + event.Group
	}
	if event.Split {
		result += " split from its group"
	}
	if len(positional) == 2 {
		if event.Disposition, err = papercuts.ParseDisposition(positional[1]); err != nil {
			return "", usagef("triage: %v", err)
		}
		result += " " + string(event.Disposition)
	}
	if err := store.AppendTriage(event); err != nil {
		return "", err
	}
	return result + "\n", nil
}

func runQueue(args []string, system System) (string, error) {
	limit := defaultQueueLength
	if len(args) > 0 {
		count, err := strconv.Atoi(args[len(args)-1])
		if len(args) != 2 || args[0] != "-n" || err != nil || count < 1 {
			return "", usagef("queue: the only option is -n <count>")
		}
		limit = count
	}
	_, groups, err := loadGroups(system)
	if err != nil {
		return "", err
	}
	queue := papercuts.RankFixQueue(groups)
	if len(queue) == 0 {
		return "The fix queue is empty.\n", nil
	}
	var output strings.Builder
	for index, group := range queue {
		if index == limit {
			fmt.Fprintf(&output, "%d more groups are not shown; use -n %d.\n", len(queue)-limit, len(queue))
			break
		}
		fmt.Fprintf(&output, "%2d. %s  %-12s x%d  last %s  %s\n", index+1, group.ID, groupStatus(group), len(group.Captures), group.LastSeen().Format(time.DateOnly), groupHead(group).Summary(100))
		if group.Note != "" {
			fmt.Fprintf(&output, "    note: %s\n", group.Note)
		}
	}
	return output.String(), nil
}

func runImport(args []string, system System) (string, error) {
	if len(args) != 1 {
		return "", usagef("import: give the path of one v0.1.0 PAPERCUTS.md log, or of one captures.jsonl from another store")
	}
	file, err := os.Open(args[0])
	if err != nil {
		return "", fmt.Errorf("import: %w", err)
	}
	// A .jsonl file is the capture log of another store, such as the store of
	// another machine. Any other file is a v0.1.0 Markdown log.
	parse := papercuts.ParseLegacyMarkdown
	if strings.HasSuffix(args[0], ".jsonl") {
		parse = papercuts.ParseCaptureLog
	}
	incoming, parseErr := parse(file)
	if err := errors.Join(parseErr, file.Close()); err != nil {
		return "", fmt.Errorf("import %s: %w", args[0], err)
	}
	store, err := openStore(system)
	if err != nil {
		return "", err
	}
	existing, err := store.Captures()
	if err != nil {
		return "", err
	}
	known := make(map[string]bool, len(existing))
	for _, capture := range existing {
		known[capture.ID] = true
	}
	imported := 0
	for _, capture := range incoming {
		if known[capture.ID] {
			continue
		}
		if err := store.AppendCapture(capture); err != nil {
			return "", err
		}
		known[capture.ID] = true
		imported++
	}
	return fmt.Sprintf("Imported %d captures from %s; %d were already present.\n", imported, args[0], len(incoming)-imported), nil
}
