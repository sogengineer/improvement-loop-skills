//declscope:core

package pullflow

import (
	"context"
	"slices"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func wantResults(t *testing.T, got []pulls.Result, want ...pulls.Result) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("結果が %v（%v のはず）", got, want)
	}
}

func TestMergeReadsBackWhyGitHubRefused(t *testing.T) {
	for want, after := range map[pulls.Result]func(w *fakeWorld){
		pulls.ResultMoved:    func(w *fakeWorld) { w.github.pulls[1].Head = "pushed" },
		pulls.ResultConflict: func(w *fakeWorld) { w.github.pulls[1].Conflict = "found" },
		pulls.ResultFailed:   func(*fakeWorld) {},
		pulls.ResultClosed:   func(w *fakeWorld) { w.github.pulls[1].State = "closed" },
		pulls.ResultMerged:   func(w *fakeWorld) { w.github.pulls[1].State = "merged" },
		pulls.ResultUnsure:   func(w *fakeWorld) { w.github.down[1] = true },
	} {
		w := newFakeWorld()
		asked := w.theme("a", 1)
		w.github.merge = func(int) error {
			after(w)
			return errFake
		}
		wantResults(t, w.run(asked), want)
	}
}

func TestMergeGivesUpAfterTwentySeconds(t *testing.T) {
	w := newFakeWorld()
	first, second := w.theme("a", 1), w.theme("b", 2)
	w.github.merge = func(int) error { return nil }
	wantResults(t, w.run(first, second), pulls.ResultUnsure, pulls.ResultUnsent)
	if w.waits != 20 || len(w.github.merges) != 1 {
		t.Fatalf("待ち %d 回・命令 %v", w.waits, w.github.merges)
	}
}

func TestMergeSeesALateMerge(t *testing.T) {
	w := newFakeWorld()
	asked := w.theme("a", 1)
	w.github.merge = func(int) error { return nil }
	w.onWait = func() { w.github.pulls[1].State = "merged" }
	wantResults(t, w.run(asked), pulls.ResultMerged)
}

func TestMergeWaitsWhileConflictIsUnknown(t *testing.T) {
	w := newFakeWorld()
	asked := w.theme("a", 1)
	w.github.pulls[1].Conflict = "unknown"
	wantResults(t, w.run(asked), pulls.ResultUnknown)
	if w.waits != 20 || len(w.github.merges) != 0 {
		t.Fatalf("待ち %d 回・命令 %v", w.waits, w.github.merges)
	}

	w = newFakeWorld()
	asked = w.theme("a", 1)
	w.github.pulls[1].Conflict = "unknown"
	w.onWait = func() {
		if w.waits == 3 {
			w.github.pulls[1].Conflict = "none"
		}
	}
	wantResults(t, w.run(asked), pulls.ResultMerged)
}

func TestMergeStopsBetweenTwoPulls(t *testing.T) {
	w := newFakeWorld()
	asked := w.theme("a", 1, 2)
	w.github.pulls[2].Draft = true
	wantResults(t, w.run(asked), pulls.ResultDraft)
	if len(w.github.merges) != 0 {
		t.Fatalf("2本目が止まるのに送った: %v", w.github.merges)
	}

	for name, fail := range map[string]func(w *fakeWorld) error{
		"断られた": func(*fakeWorld) error { return errFake },
		"聞けない": func(w *fakeWorld) error {
			w.github.down[2] = true
			return nil
		},
	} {
		w = newFakeWorld()
		asked, next := w.theme("a", 1, 2), w.theme("b", 3)
		w.github.merge = func(number int) error {
			if number == 2 {
				return fail(w)
			}
			w.github.pulls[number].State = "merged"
			return nil
		}
		want := []pulls.Result{pulls.ResultPartial, pulls.ResultMerged}
		if name == "聞けない" {
			want[1] = pulls.ResultUnsent
		}
		wantResults(t, w.run(asked, next), want...)
	}
}

func TestMergeStopsWhenChecksCannotBeAsked(t *testing.T) {
	w := newFakeWorld()
	first, second := w.theme("a", 1), w.theme("b", 2)
	w.github.checksDown = true
	wantResults(t, w.run(first, second), pulls.ResultUnsent, pulls.ResultUnsent)
	if len(w.github.merges) != 0 {
		t.Fatal(w.github.merges)
	}
}

func TestMergeLooksAtTheThemeAgainAfterTheChecks(t *testing.T) {
	for want, change := range map[pulls.Result]func(theme *Theme){
		pulls.ResultBusy:    func(theme *Theme) { theme.Pulling = true },
		pulls.ResultRefused: func(theme *Theme) { theme.Waiting = false },
	} {
		w := newFakeWorld()
		asked := w.theme("a", 1)
		w.github.pulls[1].Conflict = "unknown"
		w.onWait = func() {
			theme := w.themes["a"]
			change(&theme)
			w.themes["a"] = theme
			w.github.pulls[1].Conflict = "none"
		}
		wantResults(t, w.run(asked), want)
		if len(w.github.merges) != 0 {
			t.Fatal(w.github.merges)
		}
	}
}

func TestMergeSendsNothingAfterCancel(t *testing.T) {
	w := newFakeWorld()
	asked := w.theme("a", 1)
	ctx, cancel := context.WithCancel(context.Background())
	w.onAsked = cancel
	w.flow.Begin([]Request{asked})
	w.flow.Run(ctx)
	if got := w.flow.Merging().Items[0].Result; got != pulls.ResultUnsent || len(w.github.calls) != 0 {
		t.Fatalf("%s %v", got, w.github.calls)
	}
}

func TestMergeKeepsOneBatchAtATime(t *testing.T) {
	w := newFakeWorld()
	asked, other := w.theme("a", 1, 2), w.theme("b", 3)
	if w.flow.Merging() != nil {
		t.Fatal("始める前の様子がある")
	}
	w.onAsked = func() {
		if w.flow.Begin([]Request{other}) {
			t.Fatal("動いている間に次の組を受けた")
		}
		if b := w.flow.Merging(); b.Phase != phaseConfirming || b.EndedAt != nil || b.Items[0].Result != pulls.Pass {
			t.Fatalf("%+v", b)
		}
	}
	w.github.merge = func(number int) error {
		if b := w.flow.Merging(); b.Phase != phaseMerging {
			t.Fatalf("%+v", b)
		}
		w.github.pulls[number].State = "merged"
		return nil
	}
	wantResults(t, w.run(asked), pulls.ResultMerged)
	w.flow.Run(context.Background())
	if !slices.Equal(w.asked, []int{2}) || len(w.github.merges) != 2 {
		t.Fatalf("本人確認 %v・命令 %v", w.asked, w.github.merges)
	}

	done := w.flow.Merging()
	done.Items[0].Result, *done.EndedAt = pulls.ResultFailed, 0
	if b := w.flow.Merging(); b.Phase != phaseDone || b.Items[0].Result != pulls.ResultMerged || b.ID != 1000 {
		t.Fatalf("返した写しを書き換えると中が変わる: %+v", b)
	}
	ended := domain.Instant(*w.flow.Merging().EndedAt)
	w.now = ended.Add(10*domain.Minute - 1)
	if w.flow.Merging() == nil {
		t.Fatal("10分の前に消えた")
	}
	w.now = ended.Add(10 * domain.Minute)
	if w.flow.Merging() != nil {
		t.Fatal("10分たっても残る")
	}
	w.onAsked, w.cancel = nil, true
	if !w.flow.Begin([]Request{other}) {
		t.Fatal("終わった後に始められない")
	}
	w.flow.Run(context.Background())
	if b := w.flow.Merging(); b.Phase != phaseCanceled || b.EndedAt == nil {
		t.Fatalf("%+v", b)
	}
}

func TestMergeKeepsItsOwnCopyOfTheRequests(t *testing.T) {
	w := newFakeWorld()
	requests := []Request{w.theme("a", 1)}
	w.flow.Begin(requests)
	requests[0].Pulls[0].Head = "rewritten"
	w.flow.Run(context.Background())
	if !slices.Equal(w.github.merges, []string{"1 h1"}) {
		t.Fatal(w.github.merges)
	}
}

// WHY: -race が、様子を守らずに読み書きする形を見つけるための試験
func TestMergeCanBeReadWhileRunning(t *testing.T) {
	w := newFakeWorld()
	lanes := []string{"a", "b", "c", "d"}
	requests := make([]Request, 0, len(lanes))
	for i, lane := range lanes {
		requests = append(requests, w.theme(lane, i+1))
	}
	w.flow.Begin(requests)
	t.Run("together", func(t *testing.T) {
		t.Run("run", func(t *testing.T) {
			t.Parallel()
			w.flow.Run(context.Background())
		})
		t.Run("read", func(t *testing.T) {
			t.Parallel()
			for {
				b := w.flow.Merging()
				if b.Phase == phaseDone {
					return
				}
				b.Items[0].Result = pulls.ResultFailed
			}
		})
	})
}
