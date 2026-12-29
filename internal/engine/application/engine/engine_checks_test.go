//declscope:core

package engine

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: 出し口の断り（やり直す）と取り違えると、同じ落ちを試行の上限まで繰り返す
func TestAFailedPrePublishCheckGoesBackToAFix(t *testing.T) {
	f := newFakeFiles()
	e := testEngine(f)
	entries := []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "d", 1)}
	failedOnce := false
	out := func(o shape.Order) shape.Outcome {
		got := happy(o)
		if o.Step == domain.StepPublish && !failedOnce {
			failedOnce = true
			got.Checks = []shape.CheckResult{{Check: "pre-pr-check-command", Tree: "T1"}}
			got.Result = &result.Step{Publish: &result.Publish{Tree: "T1", Head: "h", Refused: wrap.PrePublishRefusal + "落ちた"}}
		}
		return got
	}
	var fixTask string
	for i := 0; i < 30; i++ {
		tickets := mustTickets(t, e, entries)
		if len(tickets) == 0 {
			break
		}
		tk := tickets[0]
		if tk.Lane == movedThemeLane && tk.Run.Step() == domain.StepImplement {
			fixTask = task(wrap.BriefInputs{Order: shape.Order{Round: 1, Lane: tk.Lane, Theme: "t", Step: domain.StepImplement}, Entries: entries})
		}
		entries = runTicket(t, e, f, entries, tk, out)
	}
	var publishEnds []domain.GateDecision
	for _, en := range entries {
		if en.Kind() == domain.RunEnded && en.Lane() == movedThemeLane && en.Run().Step() == domain.StepPublish {
			publishEnds = append(publishEnds, en.Decision())
		}
	}
	if len(publishEnds) != 2 || publishEnds[0] != domain.GateBack || publishEnds[1] != domain.GatePass {
		t.Fatalf("PR の公開の終わり %v（落ちたら戻す、直した後に通る）", publishEnds)
	}
	if !strings.HasPrefix(fixTask, "PR の前の検査の後の直し") {
		t.Fatalf("直しの依頼文の仕事 %q", fixTask)
	}
}

func TestPreflightRefusesWithoutAWayToCheck(t *testing.T) {
	f := newFakeFiles()
	noWay := errors.New("検査の決め方が無い")
	e := testEngine(f).WithReady(func() error { return noWay })
	f.guardErr = errors.New("ガードまで進んだ")
	if err := e.InstallGuards(context.Background()); !errors.Is(err, noWay) {
		t.Fatalf("検査の決め方の無い事前点検 %v", err)
	}
	refusal := message.Errorf("検査の決め方が無い", "There is no way to check")
	spoken := testEngine(f).WithReady(func() error { return refusal })
	spoken.opts.Language = message.English
	if err := spoken.InstallGuards(context.Background()); !errors.Is(err, message.Localize(refusal, message.English)) {
		t.Errorf("英語の事前点検の理由 %v", err)
	}
	f.guardErr = nil
	if err := testEngine(f).WithReady(func() error { return nil }).InstallGuards(context.Background()); err != nil {
		t.Fatal(err)
	}
}
