package papercuts

import (
	"reflect"
	"testing"
	"time"
)

func day(n int) time.Time { return time.Date(2026, 12, n, 12, 0, 0, 0, time.UTC) }

func groupIDs(groups []CaptureGroup) []string {
	var ids []string
	for _, group := range groups {
		ids = append(ids, group.ID)
	}
	return ids
}

func TestGroupCapturesAppliesLatestDecisionToWholeGroup(t *testing.T) {
	t.Parallel()
	captures := []Capture{{ID: "a", At: day(1)}, {ID: "b", At: day(2)}, {ID: "c", At: day(3)}}
	events := []TriageEvent{
		{At: day(4), ID: "a", Disposition: DispositionVerify},
		{At: day(4), ID: "c", Group: "a"},
		{At: day(5), ID: "c", Disposition: DispositionFix, Priority: 1, Note: "repeats"},
		{At: day(5), ID: "missing", Disposition: DispositionNoise},
	}
	groups := GroupCaptures(captures, events)
	if got, want := groupIDs(groups), []string{"a", "b"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("GroupCaptures() group IDs = %v, want %v (most recently seen first)", got, want)
	}
	merged := groups[0]
	if merged.Disposition != DispositionFix || merged.Priority != 1 || merged.Note != "repeats" || len(merged.Captures) != 2 {
		t.Errorf("group a = %+v, want fix P1 with note and 2 captures", merged)
	}
	if groups[1].Disposition != DispositionNew || !groups[1].NeedsAttention() {
		t.Errorf("group b = %+v, want an untriaged group that needs attention", groups[1])
	}
}

func TestGroupCapturesFlagsFixedFrictionThatCameBack(t *testing.T) {
	t.Parallel()
	captures := []Capture{{ID: "old", At: day(1)}, {ID: "again", At: day(9)}}
	fixed := []TriageEvent{{At: day(5), ID: "old", Disposition: DispositionFixed}}

	before := GroupCaptures(captures[:1], fixed)
	if before[0].Regressed() || before[0].NeedsAttention() {
		t.Errorf("fixed group with no later capture: Regressed() = %t, NeedsAttention() = %t; want false, false", before[0].Regressed(), before[0].NeedsAttention())
	}
	after := GroupCaptures(captures, append(fixed, TriageEvent{At: day(10), ID: "again", Group: "old"}))
	if len(after) != 1 || !after[0].Regressed() || !after[0].NeedsAttention() {
		t.Fatalf("fixed group with a later capture = %+v; want one regressed group", after)
	}
	if queue := RankFixQueue(after); len(queue) != 1 || queue[0].ID != "old" {
		t.Errorf("RankFixQueue() = %v, want the regressed group", groupIDs(queue))
	}
}

func TestGroupCapturesSurvivesGroupCycles(t *testing.T) {
	t.Parallel()
	captures := []Capture{{ID: "a", At: day(1)}, {ID: "b", At: day(2)}}
	events := []TriageEvent{{At: day(3), ID: "a", Group: "b"}, {At: day(3), ID: "b", Group: "a"}}
	groups := GroupCaptures(captures, events)
	total := 0
	for _, group := range groups {
		total += len(group.Captures)
	}
	if total != 2 {
		t.Errorf("GroupCaptures() with a cycle kept %d captures, want 2", total)
	}
}

func TestRankFixQueueOrder(t *testing.T) {
	t.Parallel()
	captures := []Capture{
		{ID: "p3", At: day(1)}, {ID: "default-old", At: day(2)}, {ID: "default-new", At: day(3)},
		{ID: "repeat", At: day(1)}, {ID: "repeat-2", At: day(2)}, {ID: "p1", At: day(1)},
		{ID: "regressed", At: day(1)}, {ID: "regressed-2", At: day(8)}, {ID: "mitigated", At: day(9)},
		{ID: "check", At: day(1)}, {ID: "untriaged", At: day(9)},
	}
	events := []TriageEvent{
		{At: day(4), ID: "p3", Disposition: DispositionFix, Priority: 3},
		{At: day(4), ID: "default-old", Disposition: DispositionFix},
		{At: day(4), ID: "default-new", Disposition: DispositionFix},
		{At: day(4), ID: "repeat-2", Group: "repeat"},
		{At: day(4), ID: "repeat", Disposition: DispositionFix},
		{At: day(4), ID: "p1", Disposition: DispositionFix, Priority: 1},
		{At: day(4), ID: "regressed", Disposition: DispositionFixed},
		{At: day(9), ID: "regressed-2", Group: "regressed"},
		{At: day(9), ID: "mitigated", Disposition: DispositionMitigated},
		{At: day(4), ID: "check", Disposition: DispositionVerify},
	}
	got := groupIDs(RankFixQueue(GroupCaptures(captures, events)))
	want := []string{"regressed", "p1", "repeat", "default-new", "default-old", "check", "p3"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("RankFixQueue() = %v, want %v", got, want)
	}
}

func TestParseDisposition(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"fix", "verify", "mitigated", "fixed", "stale", "noise"} {
		if got, err := ParseDisposition(value); err != nil || string(got) != value {
			t.Errorf("ParseDisposition(%q) = %q, %v; want %q, nil", value, got, err, value)
		}
	}
	for _, value := range []string{"", "new", "Fix", "wontfix"} {
		if got, err := ParseDisposition(value); err == nil {
			t.Errorf("ParseDisposition(%q) = %q, nil; want an error", value, got)
		}
	}
}
