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

func TestGroupCapturesFlagsClosedFrictionThatCameBack(t *testing.T) {
	t.Parallel()
	captures := []Capture{{ID: "old", At: day(1)}, {ID: "again", At: day(9)}}
	tests := []struct {
		disposition Disposition
		wantBack    bool
	}{
		{DispositionFixed, true}, {DispositionMitigated, true}, {DispositionStale, true}, {DispositionNoise, false},
	}
	for _, test := range tests {
		closed := []TriageEvent{{At: day(5), ID: "old", Disposition: test.disposition}}

		before := GroupCaptures(captures[:1], closed)
		if before[0].CameBack() || before[0].NeedsAttention() {
			t.Errorf("%s group with no later capture: CameBack() = %t, NeedsAttention() = %t; want false, false", test.disposition, before[0].CameBack(), before[0].NeedsAttention())
		}
		after := GroupCaptures(captures, append(closed, TriageEvent{At: day(10), ID: "again", Group: "old"}))
		if len(after) != 1 || after[0].CameBack() != test.wantBack || after[0].NeedsAttention() != test.wantBack {
			t.Errorf("%s group with a later capture = %+v; want one group with CameBack() = %t", test.disposition, after, test.wantBack)
		}
		if queue := RankFixQueue(after); (len(queue) == 1) != test.wantBack {
			t.Errorf("RankFixQueue() for a %s group with a later capture = %v; want it in the queue: %t", test.disposition, groupIDs(queue), test.wantBack)
		}
	}
}

func TestGroupCapturesKeepsTargetDecisionWhenACaptureJoins(t *testing.T) {
	t.Parallel()
	captures := []Capture{{ID: "lane", At: day(1)}, {ID: "repeat", At: day(6)}}
	events := []TriageEvent{
		{At: day(2), ID: "lane", Disposition: DispositionFix, Priority: 1, Note: "do not delete cwd", Ref: "https://example.invalid/pr/9"},
		{At: day(3), ID: "lane", Disposition: DispositionFixed},
		{At: day(7), ID: "repeat", Disposition: DispositionNoise},
		{At: day(8), ID: "repeat", Group: "lane"},
	}
	groups := GroupCaptures(captures, events)
	if len(groups) != 1 {
		t.Fatalf("GroupCaptures() returned %d groups, want 1", len(groups))
	}
	got := groups[0]
	if got.ID != "lane" || got.Disposition != DispositionFixed || !got.DecidedAt.Equal(day(3)) || !got.CameBack() {
		t.Errorf("group = %+v; want the lane group, still fixed on day 3, and marked as came back", got)
	}
	if got.Priority != 1 || got.Note != "do not delete cwd" || got.Ref != "https://example.invalid/pr/9" {
		t.Errorf("group = %+v; want priority, note and ref kept from the earlier fix decision", got)
	}
}

func TestGroupCapturesJoinsGroupsOnceWhenLinksPointBothWays(t *testing.T) {
	t.Parallel()
	captures := []Capture{{ID: "a", At: day(1)}, {ID: "b", At: day(2)}}
	events := []TriageEvent{{At: day(3), ID: "a", Group: "b"}, {At: day(3), ID: "b", Group: "a"}}
	groups := GroupCaptures(captures, events)
	if len(groups) != 1 || groups[0].ID != "b" || len(groups[0].Captures) != 2 {
		t.Errorf("GroupCaptures() = %+v; want one group named b with 2 captures", groups)
	}
}

func TestGroupCapturesSplitsACaptureOutOfItsGroup(t *testing.T) {
	t.Parallel()
	captures := []Capture{{ID: "a", At: day(1)}, {ID: "b", At: day(2)}, {ID: "c", At: day(3)}}
	merged := []TriageEvent{
		{At: day(4), ID: "b", Group: "a"},
		{At: day(4), ID: "c", Group: "a"},
		{At: day(5), ID: "a", Disposition: DispositionFix, Note: "kept"},
	}
	tests := []struct {
		name, split string
		want        map[string]Disposition
		wantMembers map[string]int
	}{
		{name: "a member leaves", split: "c", want: map[string]Disposition{"a": DispositionFix, "c": DispositionNew}, wantMembers: map[string]int{"a": 2, "c": 1}},
		{name: "the capture that names the group leaves", split: "a", want: map[string]Disposition{"b": DispositionFix, "a": DispositionNew}, wantMembers: map[string]int{"b": 2, "a": 1}},
	}
	for _, test := range tests {
		groups := GroupCaptures(captures, append(append([]TriageEvent{}, merged...), TriageEvent{At: day(6), ID: test.split, Split: true}))
		if len(groups) != len(test.want) {
			t.Errorf("%s: GroupCaptures() returned groups %v, want %d groups", test.name, groupIDs(groups), len(test.want))
		}
		for _, group := range groups {
			if group.Disposition != test.want[group.ID] || len(group.Captures) != test.wantMembers[group.ID] {
				t.Errorf("%s: group %s = %s with %d captures, want %s with %d", test.name, group.ID, group.Disposition, len(group.Captures), test.want[group.ID], test.wantMembers[group.ID])
			}
			if group.Disposition == DispositionFix && group.Note != "kept" {
				t.Errorf("%s: group %s lost its note", test.name, group.ID)
			}
		}
	}
	alone := GroupCaptures(captures[:1], []TriageEvent{{At: day(2), ID: "a", Disposition: DispositionNoise}, {At: day(3), ID: "a", Split: true}})
	if alone[0].Disposition != DispositionNoise {
		t.Errorf("split of a capture that has no group changed its decision to %s, want noise", alone[0].Disposition)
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
		{At: day(4), ID: "untriaged", Disposition: DispositionClarify, Priority: 3},
	}
	got := groupIDs(RankFixQueue(GroupCaptures(captures, events)))
	want := []string{"regressed", "p1", "repeat", "default-new", "default-old", "check", "untriaged", "p3"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("RankFixQueue() = %v, want %v", got, want)
	}
}

func TestParseDisposition(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"fix", "clarify", "verify", "mitigated", "fixed", "stale", "noise"} {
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
