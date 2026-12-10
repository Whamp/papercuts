# Papercuts

`papercuts` gives coding agents one command to record the friction that they meet while they do other work: a tool that fails, a document that misleads, an environment that forces a workaround. It then gives the person or agent who maintains that environment a ranked queue of what to fix, and it reports when fixed friction comes back.

Papercuts is not a product bug tracker. Send product bugs and feature requests to the product's issue tracker.

## Quick start

Install `papercuts` (see [Install](#install)). No other setup is necessary. An agent records friction from any directory:

```sh
papercuts "RELEASING.md: 'make release' fails with 'no rule to make target'. Did instead: ran scripts/release.sh. Check: correct the document or add the target."
```

Agents record friction only if their instructions tell them to. Add the output of `papercuts guidance` to the instructions that your agents always load, such as a global `AGENTS.md` or `CLAUDE.md`:

> When a tool, document or environment fails, misleads you or forces a workaround, record it at once, then continue. One command, no --help needed: `papercuts "<tool>: <exact command> -> <what went wrong>. Did instead: <workaround>. Check: <what to verify or fix>"`. Skip your own typos and expected test failures.

## What a capture contains

A capture is one description of one instance of friction. A good capture lets a reader who has no other context name three things: the component, the exact action that failed, and the next check. The template in the guidance asks for these three things.

Papercuts adds the facts that an agent often reports wrongly or not at all: the time, the working directory, the host name, and the agent runtime, session and model when the environment shows them (Pi, Claude Code and Codex). Each capture gets a stable ID of eight hexadecimal digits.

Do not put a secret value in a capture.

## Review and triage

```sh
papercuts list                 # groups that need attention
papercuts show 2bc412b4        # one capture, its group and its triage decision
papercuts triage 2bc412b4 fix --priority 1 --note "refuse a base that is not a branch"
papercuts triage 9f0c11aa --group 2bc412b4   # a repeat of the same friction
papercuts queue                # ranked work queue
```

A group is a set of captures that report the same friction. A triage decision applies to the whole group. The dispositions are:

| Disposition | Meaning |
| --- | --- |
| `fix` | Needs a fix or a safeguard. |
| `clarify` | Nothing is broken. Agents need an instruction or a corrected document. |
| `verify` | Needs a named check before a decision. |
| `mitigated` | A workaround or guidance exists, and no fix is planned. |
| `fixed` | Was fixed. |
| `stale` | The tool or setup is no longer in use. |
| `noise` | Not friction: a corrected own mistake or an expected failure. |

`papercuts queue` shows the groups with the disposition `fix`, `clarify` or `verify` and each group that came back. It ranks the groups that came back first, then by priority (1 is the highest, 2 is the default), then by the number of repeats, then by the most recent capture.

A group that is `fixed`, `mitigated` or `stale` is closed. When a capture that is newer than that decision joins the group, the group shows `CAME BACK` and moves to the top of the queue. This is how Papercuts shows that friction came back. A `noise` group stays closed.

`triage <id> --group <other id>` merges the group of the first capture into the group of the second, and the decision of the second group stays. A later decision keeps the priority, note and reference of the group unless the command gives new values. `triage <id> --split` takes a capture out of its group, to correct a wrong merge.

## A weekly triage

A capture tells you what got in the way of an agent. It does not tell you whose fault that was. In practice many captures are not defects: the agent lacked context, an instruction was unclear, or the tool is not yours to fix. Decide that at triage, not at capture time.

We recommend a triage once a week, by a person or by an agent that recommends and asks:

1. Run `papercuts list`. Join each repeat to its group with `triage <id> --group <id>`.
2. For each new group, check three things before a decision. Is the tool still in use? Is it yours to change? Did your own instructions lead the agent there?
3. Choose `fix`, `clarify`, or a closed disposition, and write the next step in `--note`.
4. Read `papercuts queue`. A group marked `CAME BACK` means that an earlier fix or clarification did not hold.

If an agent does the triage, let it propose the decisions and ask you where it cannot tell a defect from a misunderstanding. Keep your answers as examples for the next run. Let it change tools or instructions on its own only when you agree with its proposals most of the time.

## Data

Papercuts keeps two append-only files in one directory, `~/.papercuts` by default. Set `PAPERCUTS_DIR` to use a different directory.

| File | Content |
| --- | --- |
| `captures.jsonl` | One JSON object per capture. |
| `triage.jsonl` | One JSON object per triage decision. The current state is the result of all decisions in order. |

Each capture and each triage decision is one complete line, appended with a single write and synced, so agents can capture at the same time without a lock. Papercuts creates the directory and the files on first use. On Linux and macOS only the owner can read them. Papercuts never rewrites or deletes a line.

Papercuts targets local filesystems on Linux, macOS, and Windows. Append behavior on network, FUSE, and cloud-synced filesystems depends on that filesystem and is not guaranteed.

## Upgrade from v0.1.0

Version 0.2 replaces the Markdown logs with the store above. It does not change or delete a v0.1.0 log.

- Commands written for v0.1.0 still record the friction: `papercuts capture --severity <level> [--global|--project] [--reporter <label>] [--model <name>] [--stdin] "<text>"`. Severity, reporter and model are stored when given. They are no longer necessary. Options can stand before or after a quoted description.
- There is one store for all directories. `--global`, `--project`, `--global-path` and `PAPERCUTS_GLOBAL_PATH` have no effect.
- `papercuts init` does nothing and succeeds. Papercuts no longer writes to `AGENTS.md`; use `papercuts guidance`.
- To bring old captures into the store, run `papercuts import <path to PAPERCUTS.md>` for each old log. You can repeat the command safely: a capture that is already present is not added again.

## More than one machine

Each machine has its own store. To triage in one place, copy the `captures.jsonl` of the other machine and import it: `papercuts import <path to captures.jsonl>`. The file name must end in `.jsonl`. You can repeat the command safely. Triage decisions stay in the store where you made them.

## Install

### Linux and macOS

```sh
curl --proto '=https' --tlsv1.2 --fail --silent --show-error --location https://raw.githubusercontent.com/Whamp/papercuts/master/install.sh | sh
```

The installer detects the operating system and architecture, verifies the release checksum, and installs the latest stable version to `~/.local/bin`. When that directory is not on `PATH`, it prints the command needed for the current shell.

To install a specific version:

```sh
curl --proto '=https' --tlsv1.2 --fail --silent --show-error --location https://raw.githubusercontent.com/Whamp/papercuts/master/install.sh | PAPERCUTS_VERSION=v0.1.0 sh
```

### Windows

Run in PowerShell:

```powershell
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12; irm https://raw.githubusercontent.com/Whamp/papercuts/master/install.ps1 | iex
```

The installer verifies the release checksum and installs the latest stable version to `$HOME\bin`. When that directory is not on the user `PATH`, it prints a command that adds it.

To install a specific version:

```powershell
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12; $env:PAPERCUTS_VERSION = 'v0.1.0'; irm https://raw.githubusercontent.com/Whamp/papercuts/master/install.ps1 | iex
```

Rerun the installer to upgrade, or set `PAPERCUTS_VERSION` to install or restore a specific release. Set `PAPERCUTS_INSTALL_DIR` to override the installation directory. The installers do not modify shell profiles or `PATH`.

### Alternative installation methods

Download a platform archive and `checksums.txt` from [GitHub Releases](https://github.com/Whamp/papercuts/releases) for a fully manual installation. Verify the selected archive with `sha256sum` on Linux, `shasum --algorithm 256` on macOS, or `Get-FileHash -Algorithm SHA256` on Windows before extracting and copying the executable to a directory on `PATH`.

GitHub CLI users can additionally verify release provenance:

```sh
gh attestation verify papercuts_0.1.0_linux_amd64.tar.gz --repo Whamp/papercuts
```

Initial macOS and Windows binaries are unsigned, so Gatekeeper or SmartScreen may warn. Checksums and GitHub attestations verify artifact integrity and provenance; they do not replace Apple Developer ID or Microsoft Authenticode signing. Do not disable platform security globally to run Papercuts.

Developers with Go 1.24 or newer can install a pinned version directly:

```sh
go install github.com/Whamp/papercuts/cmd/papercuts@v0.1.0
```

## Upgrade, rollback, and uninstall

Rerun the installer to upgrade. Set `PAPERCUTS_VERSION` to a previously published version to roll back. The installer verifies the selected archive before it replaces the executable, and published versions are immutable. A v0.1.0 executable does not read the v0.2 store.

To uninstall, delete the executable. Papercuts leaves the store in place. Delete the store separately only when you intend to delete its contents.

## Develop

Papercuts requires Go 1.24 or newer.

```sh
go test ./...
go test -race ./...
go vet ./...
GOTOOLCHAIN=go1.26.5 go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.12.2 run ./...
GOTOOLCHAIN=go1.26.5 go run golang.org/x/vuln/cmd/govulncheck@v1.6.0 ./...
go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.11
uvx zizmor==1.26.1 --pedantic .github/workflows
```

The pinned `go run` commands use the patched release toolchain and keep local golangci-lint behavior aligned with CI without requiring a separate installation. Native and cross-compilation CI retain Go 1.24 compatibility coverage. The final command uses [`uvx`](https://docs.astral.sh/uv/guides/tools/). CI enforces both workflow checks with immutable tool and action pins.

Build the command:

```sh
go build ./cmd/papercuts
```

The release pipeline compiles Linux, macOS, and Windows binaries for `amd64` and `arm64`. Native CI runs the concurrent-append test and the command smoke test on each operating system; cross-compilation alone does not prove those semantics.
