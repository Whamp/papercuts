package cli

// GuidanceRow is the text that belongs in always-loaded agent instructions.
// It must stay at or below 50 words; TestGuidanceRowStaysShort enforces that.
const GuidanceRow = `When a tool, document or environment fails, misleads you or forces a workaround, record it at once, then continue. One command, no --help needed: ` +
	"`papercuts \"<tool>: <exact command> -> <what went wrong>. Did instead: <workaround>. Check: <what to verify or fix>\"`" +
	`. Skip your own typos and expected test failures.`

const helpText = `Record friction that an agent meets while it does other work, so that it gets fixed.

Record friction. This works from any directory and needs no setup:
  papercuts "<tool>: <exact command> -> <what went wrong>. Did instead: <workaround>. Check: <what to verify or fix>"

A good capture names the tool, the exact failing command and the next check:
  papercuts "pi-subagents 0.65.1: a run reported 'failed: produced no output' although the child finished and wrote its report. Did instead: read the report file. Check: how the parent detects child output."
  papercuts "RELEASING.md: 'make release' fails with 'no rule to make target'. Did instead: ran scripts/release.sh. Check: correct the document or add the target."
Do not capture your own typos, a test that fails because of the bug you are fixing, or a secret value.

Review and triage:
  papercuts list [--all]                Groups that need attention; --all shows every group
  papercuts show <id>                   One capture with its group and triage decision
  papercuts triage <id> <disposition> [--priority 1-3] [--note <text>] [--ref <url>]
  papercuts triage <id> --group <id>    Mark a capture as a repeat of another capture
  papercuts triage <id> --split         Take a capture out of its group
  papercuts queue [-n <count>]          Ranked work queue; friction that came back is first
  papercuts import <file>               Import a v0.1.0 Markdown log, or captures.jsonl of another machine; safe to repeat
  papercuts guidance                    Print the short instruction to add to always-loaded agent instructions
  papercuts version

Dispositions: fix, clarify, verify, mitigated, fixed, stale, noise.
Data: $PAPERCUTS_DIR or ~/.papercuts (captures.jsonl and triage.jsonl, append-only).
The v0.1.0 form 'papercuts capture --severity <level> [--global] "<text>"' still works. 'papercuts init' does nothing.
`
