//declscope:core

package pullflow

import (
	"slices"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
)

func TestActRefusesAnotherSetOfPulls(t *testing.T) {
	w := newFakeWorld()
	all := w.theme("a", 1, 2).Pulls
	other := all[1]
	other.Repo = "o/s"
	for name, seen := range map[string][]Seen{
		"無い":        nil,
		"足りない":      all[:1],
		"余る":        append(slices.Clone(all), Seen{Repo: fakeRepo, Number: 3, Head: "h3"}),
		"同じ PR が2回": {all[0], all[0]},
		"別のリポジトリ":   {all[0], other},
	} {
		if got := w.flow.Act("l", "a", actApprove, seen); got != "refused" {
			t.Errorf("%s: %s", name, got)
		}
		w.themes["b"] = w.themes["a"]
		if got := w.run(Request{Loop: "l", Lane: "b", Pulls: seen}); !slices.Equal(got, []pulls.Result{pulls.ResultRefused}) {
			t.Errorf("%s: %v", name, got)
		}
	}
	if got := w.flow.Act("l", "missing", actApprove, all); got != "refused" {
		t.Error("無い要求", got)
	}
	if got := w.flow.Act("l", "a", "merge", all); got != "refused" {
		t.Error("知らない操作", got)
	}
	theme := w.themes["a"]
	theme.Waiting = false
	w.themes["a"] = theme
	if got := w.flow.Act("l", "a", actWithdraw, all); got != "refused" {
		t.Error("マージ待ちでない", got)
	}
	if len(w.github.calls) != 0 || len(w.record.marks) != 0 {
		t.Fatal(w.github.calls, w.record.marks)
	}
}

func TestActApproveRemovesDraftThenRecords(t *testing.T) {
	w := newFakeWorld()
	seen := w.theme("a", 1, 2).Pulls
	w.github.pulls[1].Draft = true
	w.github.patches["h1"], w.github.patches["h2"] = "p1", "p2"
	if got := w.flow.Act("l", "a", actApprove, seen); got != "recorded" {
		t.Fatal(got)
	}
	want := []pulls.Mark{
		pulls.NewMark(1000, fakeRepo, 1, pulls.KindApprove, "h1", "p1").Into("main"),
		pulls.NewMark(1000, fakeRepo, 2, pulls.KindApprove, "h2", "p2").Into("main"),
	}
	if !slices.Equal(w.record.marks, want) || w.github.pulls[1].Draft {
		t.Fatalf("%+v", w.record.marks)
	}
	if !slices.Contains(w.github.calls, "patch main h1") {
		t.Fatal(w.github.calls)
	}
}

func TestActApproveWritesNothingWhenOnePullFails(t *testing.T) {
	for name, one := range map[string]struct {
		want  string
		spoil func(w *fakeWorld)
	}{
		"聞けない":  {"failed", func(w *fakeWorld) { w.github.down[2] = true }},
		"閉じている": {"closed", func(w *fakeWorld) { w.github.pulls[2].State = "closed" }},
		"先頭が違う": {"moved", func(w *fakeWorld) { w.github.pulls[2].Head = "pushed" }},
		"取り込む先が違う": {"moved", func(w *fakeWorld) {
			w.github.pulls[2].Base = "other"
			w.github.setDraft = func(int, bool) error { panic("見た物と違う PR の draft を外した") }
		}},
		"外れない": {"failed", func(w *fakeWorld) { w.github.setDraft = func(int, bool) error { return nil } }},
		"外す間に push": {"moved", func(w *fakeWorld) {
			w.github.setDraft = func(number int, draft bool) error {
				w.github.pulls[number].Draft, w.github.pulls[number].Head = draft, "pushed"
				return nil
			}
		}},
	} {
		w := newFakeWorld()
		seen := w.theme("a", 1, 2).Pulls
		w.github.pulls[2].Draft = true
		one.spoil(w)
		if got := w.flow.Act("l", "a", actApprove, seen); got != one.want || len(w.record.marks) != 0 {
			t.Errorf("%s: %s %+v", name, got, w.record.marks)
		}
	}
}

func TestActReportsARecordThatCannotBeWritten(t *testing.T) {
	w := newFakeWorld()
	seen := w.theme("a", 1).Pulls
	w.record.writeErr = errFake
	if got := w.flow.Act("l", "a", actApprove, seen); got != "failed" {
		t.Fatal(got)
	}
}

func TestActWithdrawDoesNotAskGitHub(t *testing.T) {
	w := newFakeWorld()
	seen := w.theme("a", 1, 2).Pulls
	if got := w.flow.Act("l", "a", actWithdraw, seen); got != "recorded" || len(w.record.marks) != 2 {
		t.Fatal(got, w.record.marks)
	}
	if len(w.github.calls) != 0 {
		t.Fatal(w.github.calls)
	}
}

func TestActSwitchesDraftAndReadsItBack(t *testing.T) {
	w := newFakeWorld()
	seen := w.theme("a", 1).Pulls
	if got := w.flow.Act("l", "a", actDraft, seen); got != "recorded" || !w.github.pulls[1].Draft {
		t.Fatal(got)
	}
	if got := w.flow.Act("l", "a", actReady, seen); got != "recorded" || w.github.pulls[1].Draft {
		t.Fatal(got)
	}
	w.github.setDraft = func(int, bool) error { return errFake }
	if got := w.flow.Act("l", "a", actDraft, seen); got != "failed" {
		t.Fatal(got)
	}
	w.github.pulls[1].State = "merged"
	if got := w.flow.Act("l", "a", actReady, seen); got != "closed" {
		t.Fatal(got)
	}
	if len(w.record.marks) != 0 {
		t.Fatal(w.record.marks)
	}
}

func TestApprovalFollowsTheSamePatch(t *testing.T) {
	w := newFakeWorld()
	w.needed = true
	asked := w.theme("a", 1)
	w.github.patches["h1"] = "p"
	if got := w.flow.Act("l", "a", actApprove, asked.Pulls); got != "recorded" {
		t.Fatal(got)
	}
	w.github.pulls[1].Head, asked.Pulls[0].Head = "rebased", "rebased"

	view, blocked := w.flow.Look(w.themes["a"], *w.github.pulls[1])
	if view.State != "changed" || view.At == nil || *view.At != 1000 || !view.Needed || blocked != pulls.ResultUnapproved {
		t.Fatalf("%+v %s", view, blocked)
	}
	wantResults(t, w.run(asked), pulls.ResultUnapproved)

	w.github.patches["rebased"] = "p"
	if view, blocked = w.flow.Look(w.themes["a"], *w.github.pulls[1]); view.State != "approved" || blocked != pulls.Pass {
		t.Fatalf("%+v %s", view, blocked)
	}
	w.record.readErr = errFake
	wantResults(t, w.run(asked), pulls.ResultUnapproved)
	w.record.readErr = nil

	w.github.pulls[1].Base = ""
	if view, _ = w.flow.Look(w.themes["a"], *w.github.pulls[1]); view.State != "changed" {
		t.Fatalf("取り込む先が分からないのに効いた: %+v", view)
	}
	w.github.pulls[1].Base = "main"
	wantResults(t, w.run(asked), pulls.ResultMerged)
}

func TestApprovalEndsWhenTheBaseChanges(t *testing.T) {
	w := newFakeWorld()
	w.needed = true
	asked := w.theme("a", 1)
	w.github.patches["h1"] = "p"
	if got := w.flow.Act("l", "a", actApprove, asked.Pulls); got != "recorded" {
		t.Fatal(got)
	}
	w.github.pulls[1].Base = "other"
	wantResults(t, w.run(asked), pulls.ResultMoved)

	asked.Pulls[0].Base = "other"
	w.github.patches["h1"] = "wider"
	if view, blocked := w.flow.Look(w.themes["a"], *w.github.pulls[1]); view.State != "changed" || blocked != pulls.ResultUnapproved {
		t.Fatalf("%+v %s", view, blocked)
	}
	wantResults(t, w.run(asked), pulls.ResultUnapproved)
	if len(w.github.merges) != 0 {
		t.Fatal(w.github.merges)
	}

	w.github.patches["h1"] = "p"
	wantResults(t, w.run(asked), pulls.ResultMerged)
}

func TestLookGivesTheSameReasonsAsTheMerge(t *testing.T) {
	w := newFakeWorld()
	w.theme("a", 1)
	pull := *w.github.pulls[1]
	view, blocked := w.flow.Look(w.themes["a"], pull)
	if view.State != "none" || view.At != nil || blocked != pulls.Pass || len(w.github.calls) != 0 {
		t.Fatalf("%+v %s %v", view, blocked, w.github.calls)
	}
	pull.Checks = "running"
	if _, blocked = w.flow.Look(w.themes["a"], pull); blocked != pulls.ResultChecks {
		t.Fatal(blocked)
	}
	pull.Queue = true
	if _, blocked = w.flow.Look(w.themes["a"], pull); blocked != pulls.ResultQueue {
		t.Fatal(blocked)
	}
	pull.Number = 9
	if _, blocked = w.flow.Look(w.themes["a"], pull); blocked != pulls.ResultRefused {
		t.Fatal(blocked)
	}
	if _, blocked = w.flow.Look(Theme{}, pull); blocked != pulls.ResultRefused {
		t.Fatal(blocked)
	}
}
