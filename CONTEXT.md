# Papercuts

Papercuts records the friction that agents meet while they work, and turns the records into a ranked queue of fixes for the person or agent who maintains the environment.

## Language

**Papercut**:
A concrete instance of friction that an agent meets while it does another task: a tool that fails, a document that misleads, an environment that forces a workaround.
_Avoid_: Issue, complaint

**Capture**:
One recorded papercut. Also the act of recording it. A capture has a stable ID and is never changed after it is written.
_Avoid_: Report, ticket, entry

**Store**:
The one directory that holds all captures and all triage decisions for a user, for every project and every agent runtime.
_Avoid_: Log, project scope, global scope

**Detected context**:
The facts that Papercuts reads from the environment at capture time: time, working directory, host, and agent runtime, session and model. The caller does not supply them.
_Avoid_: Attribution

**Group**:
A set of captures that report the same friction. The group is named after one of its captures.
_Avoid_: Cluster, duplicate

**Disposition**:
The triage decision for a group: fix, clarify, verify, mitigated, fixed, stale or noise. A group without a decision is new.
_Avoid_: Status, resolution

**Came back**:
The state of a group that was closed as fixed, mitigated or stale and then got a newer capture. It shows that the friction returned.
_Avoid_: Regression, reopened

**Queue**:
The ranked list of groups that need work: each group that came back, and each group with the disposition fix, clarify or verify.
_Avoid_: Backlog

**Guidance**:
The short instruction, at most 50 words, that tells an agent when and how to capture. It belongs in the instructions that an agent always loads.
