//declscope:core

package boardview_test

import (
	"reflect"
	"slices"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestAStoppedLoopsViewNeverDependsOnNow(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		r := rulesRecord(t)
		if rapid.Bool().Draw(t, "followEnded") {
			r.add(domain.NewEscalatedEntry(r.stamp("", 0), domain.RunTimeLimit, "", 0).WithNote(engine.FollowEndNote))
		}
		s := boardview.Snapshot{Entries: r.entries, SignalAt: r.at}
		later := r.at + domain.Instant(rapid.IntRange(1, 100_000).Draw(t, "later"))*minute
		if now, then := boardview.Build(s, r.at), boardview.Build(s, later); !reflect.DeepEqual(now, then) {
			t.Fatalf("今の時刻で変わる:\n%+v\n%+v", now, then)
		}
	})
}

func TestTheViewIsReusedOnlyWhileTheRunnerIsDownAndNothingChanged(t *testing.T) {
	r := newRecord(t, 1)
	r.intake("r1", "甲")
	base := boardview.Snapshot{Entries: r.entries, MainHead: "m", SignalAt: minute, PullBase: "p"}
	var kept boardview.Reused
	first := kept.View(base, r.at)
	if again := kept.View(base, r.at+minute); again != first {
		t.Fatal("変わらないのに作り直した")
	}
	for name, change := range map[string]func(*boardview.Snapshot){
		"main の先頭": func(s *boardview.Snapshot) { s.MainHead = "n" },
		"合図の時刻":    func(s *boardview.Snapshot) { s.SignalAt++ },
		"PR の元":    func(s *boardview.Snapshot) { s.PullBase = "q" },
		"読み直した記録":  func(s *boardview.Snapshot) { s.Entries = slices.Clone(s.Entries) },
		"増えた記録":    func(s *boardview.Snapshot) { s.Entries = append(s.Entries, s.Entries[0]) },
		"動き出した":    func(s *boardview.Snapshot) { s.Held = true },
	} {
		kept = boardview.Reused{}
		before, next := kept.View(base, r.at), base
		change(&next)
		if kept.View(next, r.at) == before {
			t.Errorf("%s: 前の View を使い回した", name)
		}
	}
	held := base
	held.Held = true
	running := kept.View(held, r.at)
	if kept.View(held, r.at) == running {
		t.Error("動いているループの View を使い回した")
	}
	if kept.View(base, r.at).Runner.State != "down" {
		t.Error("止まった後に、動いていた時の View を使い回した")
	}
}
