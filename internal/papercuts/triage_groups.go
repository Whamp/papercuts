package papercuts

import (
	"fmt"
	"sort"
	"time"
)

// Disposition is the triage decision for a group of captures.
type Disposition string

const (
	// DispositionNew marks a group that nobody has triaged yet.
	DispositionNew Disposition = "new"
	// DispositionFix marks friction that needs a fix or a safeguard.
	DispositionFix Disposition = "fix"
	// DispositionVerify marks friction that needs a named check before a decision.
	DispositionVerify Disposition = "verify"
	// DispositionMitigated marks friction with a known workaround or guidance and no planned fix.
	DispositionMitigated Disposition = "mitigated"
	// DispositionFixed marks friction that was fixed.
	DispositionFixed Disposition = "fixed"
	// DispositionStale marks friction in a tool or setup that is no longer in use.
	DispositionStale Disposition = "stale"
	// DispositionNoise marks a capture that is not friction: a corrected own mistake or an expected failure.
	DispositionNoise Disposition = "noise"
)

// defaultPriority ranks a fix-queue group that has no explicit priority.
const defaultPriority = 2

// ParseDisposition converts a triage command word to a Disposition.
func ParseDisposition(value string) (Disposition, error) {
	for _, disposition := range []Disposition{DispositionFix, DispositionVerify, DispositionMitigated, DispositionFixed, DispositionStale, DispositionNoise} {
		if value == string(disposition) {
			return disposition, nil
		}
	}
	return "", fmt.Errorf("unknown disposition %q; use fix, verify, mitigated, fixed, stale, or noise", value)
}

// TriageEvent is one appended triage decision. ID names a capture. Group
// merges the group of that capture into the group of another capture, and
// keeps the decision of that other group. Disposition applies to the whole
// group that the capture belongs to at that time. Priority, Note and Ref
// replace the value of the group only when they are set.
type TriageEvent struct {
	At          time.Time   `json:"at"`
	ID          string      `json:"id"`
	Disposition Disposition `json:"disposition,omitempty"`
	Group       string      `json:"group,omitempty"`
	// Priority is 1 (highest) to 3; 0 means not set.
	Priority int    `json:"priority,omitempty"`
	Note     string `json:"note,omitempty"`
	Ref      string `json:"ref,omitempty"`
}

// CaptureGroup is a set of captures that report the same friction, with the
// latest triage decision for the set.
type CaptureGroup struct {
	// ID is the ID of the capture that the group is named after.
	ID string
	// Captures holds the members, oldest first.
	Captures    []Capture
	Disposition Disposition
	Priority    int
	Note        string
	Ref         string
	// DecidedAt is the time of the latest disposition; zero for a new group.
	DecidedAt time.Time
}

// LastSeen returns the time of the newest capture in the group.
func (g CaptureGroup) LastSeen() time.Time {
	return g.Captures[len(g.Captures)-1].At
}

// CameBack reports whether friction that was closed as fixed, mitigated or
// stale was captured again: the group has a capture that is newer than the
// decision. Noise stays closed.
func (g CaptureGroup) CameBack() bool {
	closed := g.Disposition == DispositionFixed || g.Disposition == DispositionMitigated || g.Disposition == DispositionStale
	return closed && g.LastSeen().After(g.DecidedAt)
}

// NeedsAttention reports whether the group still needs triage or work.
func (g CaptureGroup) NeedsAttention() bool {
	open := g.Disposition == DispositionNew || g.Disposition == DispositionFix || g.Disposition == DispositionVerify
	return open || g.CameBack()
}

// GroupCaptures replays the triage log, one event at a time, over the
// captures and returns the groups, most recently seen first. Events that name
// an unknown capture are ignored.
func GroupCaptures(captures []Capture, events []TriageEvent) []CaptureGroup {
	// parent links each capture to the capture that its group is named after.
	// Only a group head is ever linked, and never to a member of its own
	// group, so the links cannot form a cycle.
	parent := make(map[string]string, len(captures))
	for _, capture := range captures {
		parent[capture.ID] = capture.ID
	}
	head := func(id string) string {
		for parent[id] != id {
			id = parent[id]
		}
		return id
	}
	decisions := make(map[string]CaptureGroup)
	for _, event := range events {
		if _, known := parent[event.ID]; !known {
			continue
		}
		if _, known := parent[event.Group]; known {
			from, to := head(event.ID), head(event.Group)
			if from != to {
				parent[from] = to
				delete(decisions, from)
			}
		}
		if event.Disposition == "" {
			continue
		}
		id := head(event.ID)
		decision := decisions[id]
		decision.Disposition, decision.DecidedAt = event.Disposition, event.At
		if event.Priority != 0 {
			decision.Priority = event.Priority
		}
		if event.Note != "" {
			decision.Note = event.Note
		}
		if event.Ref != "" {
			decision.Ref = event.Ref
		}
		decisions[id] = decision
	}

	groups := make(map[string]*CaptureGroup)
	var order []string
	for _, capture := range captures {
		id := head(capture.ID)
		group, ok := groups[id]
		if !ok {
			decision := decisions[id]
			decision.ID = id
			if decision.Disposition == "" {
				decision.Disposition = DispositionNew
			}
			group = &decision
			groups[id] = group
			order = append(order, id)
		}
		group.Captures = append(group.Captures, capture)
	}

	result := make([]CaptureGroup, 0, len(order))
	for _, id := range order {
		group := groups[id]
		sort.SliceStable(group.Captures, func(i, j int) bool { return group.Captures[i].At.Before(group.Captures[j].At) })
		result = append(result, *group)
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].LastSeen().After(result[j].LastSeen()) })
	return result
}

// RankFixQueue returns the groups that need work, most urgent first: groups
// that came back, then priority, then number of repeats, then recency. A group
// needs work when it has the disposition fix or verify, or when it came back.
func RankFixQueue(groups []CaptureGroup) []CaptureGroup {
	var queue []CaptureGroup
	for _, group := range groups {
		if group.Disposition == DispositionFix || group.Disposition == DispositionVerify || group.CameBack() {
			queue = append(queue, group)
		}
	}
	priority := func(group CaptureGroup) int {
		if group.Priority == 0 {
			return defaultPriority
		}
		return group.Priority
	}
	sort.SliceStable(queue, func(i, j int) bool {
		a, b := queue[i], queue[j]
		if a.CameBack() != b.CameBack() {
			return a.CameBack()
		}
		if priority(a) != priority(b) {
			return priority(a) < priority(b)
		}
		if len(a.Captures) != len(b.Captures) {
			return len(a.Captures) > len(b.Captures)
		}
		return a.LastSeen().After(b.LastSeen())
	})
	return queue
}
