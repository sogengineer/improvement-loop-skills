//declscope:core

package engine

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const steeringLane = "r1/t"

type steeringRecord struct {
	t       *testing.T
	entries []domain.Entry
	tokens  map[string]int64
}

func (s *steeringRecord) stamp(lane string) domain.Stamp {
	return domain.NewStamp(domain.Instant(1000*(len(s.entries)+1)), 1, lane, s.tokens[lane])
}

func (s *steeringRecord) issue(id domain.StepID, slice string) string {
	lane, theme := steeringLane, "t"
	switch {
	case id == domain.StepIntake:
		lane, theme = "r1", ""
	case slice != "":
		lane += "/" + slice
	}
	s.tokens[lane]++
	s.entries = append(s.entries, domain.NewIssuedEntry(s.stamp(lane), domain.NewRun(id, domain.NewTarget(theme, slice), 1), 1_000_000))
	return lane
}

func (s *steeringRecord) run(id domain.StepID, slice string, d domain.GateDecision, r result.Step) {
	s.t.Helper()
	lane := s.issue(id, slice)
	raw, err := encodeResult(&r)
	if err != nil {
		s.t.Fatal(err)
	}
	e, err := domain.NewJudgedEntry(s.stamp(lane), s.entries[len(s.entries)-1].Run(), d, slice != "" || id == domain.StepPublish, raw)
	if err != nil {
		s.t.Fatal(err)
	}
	s.entries = append(s.entries, e)
}

func (s *steeringRecord) steer(text string) {
	s.entries = append(s.entries, domain.NewSteeredEntry(domain.NewStamp(domain.Instant(1000*(len(s.entries)+1)), 1, steeringLane, 0), text))
}

func (s *steeringRecord) brief(id domain.StepID, slice string) wrap.BriefInputs {
	lane := steeringLane
	if slice != "" {
		lane += "/" + slice
	}
	return wrap.BriefInputs{Order: shape.Order{Round: 1, Lane: lane, Theme: "t", Slice: slice, Step: id, Attempt: 1}, Entries: s.entries}
}

func steeringAdopted(t *testing.T) *steeringRecord {
	t.Helper()
	s := &steeringRecord{t: t, tokens: map[string]int64{}, entries: []domain.Entry{domain.NewLoopStartedEntry(1, "v", "d", 1)}}
	s.run(domain.StepIntake, "", domain.GatePass, result.Step{Intake: &result.Intake{Requests: []result.Request{{ID: "q1", Source: "human", Verdict: verdictAdopt, Theme: "t"}}}})
	return s
}

func (s *steeringRecord) designed() {
	s.run(domain.StepDesign, "", domain.GatePass, result.Step{Design: &result.Design{Criteria: []result.Criterion{{ID: "c1"}},
		Slices: []result.SlicePlan{{ID: "s1", Files: []string{"a.go"}}}}})
}

func TestSteeringReachesTheBriefsAndTheFixTask(t *testing.T) {
	s := steeringAdopted(t)
	s.steer("設計の前の指定")
	s.designed()
	s.steer("スライスの前の指定\r## 見出し\n\n- 別の指示")
	if got := decided(GivenTo(domain.StepImplement, s.brief(domain.StepImplement, "s1").Order, s.entries).Decided); got != "- 人の追加の指定 steer-1: 設計の前の指定\n"+
		"- 人の追加の指定 steer-2: スライスの前の指定\n  > ## 見出し\n  > - 別の指示" {
		t.Fatalf("スライスの依頼文の決まったこと: %q", got)
	}
	if got := task(s.brief(domain.StepImplement, "s1")); strings.HasPrefix(got, steerTask) {
		t.Fatalf("スライスの仕事が追加の指定の直しになった: %q", got)
	}
	s.run(domain.StepImplement, "s1", domain.GatePass, result.Step{Implement: &result.Implement{Commits: []string{"a"}}})
	got := task(s.brief(domain.StepImplement, ""))
	if !strings.HasPrefix(got, steerTask) || strings.Contains(got, "steer-1") || !strings.Contains(got, "steer-2") {
		t.Fatalf("追加の指定の直しは、まだの指定だけを並べる: %q", got)
	}
	s.run(domain.StepCheck, "", domain.GateBack, result.Step{Check: &result.Check{Failures: "落ちた"}})
	if got := task(s.brief(domain.StepImplement, "")); !strings.HasPrefix(got, "検査の後の直し") {
		t.Fatalf("戻された直しが先にならない: %q", got)
	}
	for _, id := range []domain.StepID{domain.StepDesign, domain.StepReview, domain.StepAccept} {
		if got := decided(GivenTo(id, s.brief(id, "").Order, s.entries).Decided); strings.Count(got, "人の追加の指定") != 2 {
			t.Errorf("%s の決まったこと: %q", id, got)
		}
	}
}

func TestADesignThatTakesTheIdOfASteeringIsRedone(t *testing.T) {
	p := progress.FoldWith(steeringAdopted(t).entries, Readings)
	for id, want := range map[string]domain.GateDecision{"c1": domain.GatePass, "steer": domain.GatePass, "steer-login": domain.GateRedo, progress.SteerID(1): domain.GateRedo, progress.SteerID(20): domain.GateRedo} {
		facts := designFacts(&result.Design{Criteria: []result.Criterion{{ID: "c0", Verify: "見る"}, {ID: id, Verify: "見る"}},
			Slices: []result.SlicePlan{{ID: "s1", Files: []string{"a.go"}}}})
		if got := step.Judge(domain.NewRun(domain.StepDesign, domain.NewTarget("t", ""), 1), p, facts); got.Decision() != want {
			t.Errorf("条件の id が %s の設計: %s（欲しいのは %s）", id, got.Decision(), want)
		}
	}
}

func TestEverySteeringRefusalHasItsOwnSign(t *testing.T) {
	check := func(name string, s *steeringRecord, lane, text string, want SteerRefusal) {
		t.Helper()
		if got := CheckSteer(s.entries, lane, text); got != want {
			t.Errorf("%s: %q（欲しいのは %q）", name, got, want)
		}
	}
	s := steeringAdopted(t)
	check("起動の行が無い", s, steeringLane, "指定", "")
	for _, lane := range []string{"", "r1", "r1/x", "r2/t", "r1/t/s1"} {
		check("レーン "+lane, s, lane, "指定", SteerUnknown)
	}
	check("空白だけ", s, steeringLane, " \n　", SteerEmpty)
	check("ちょうど2,000字", s, steeringLane, strings.Repeat("字", 2000), "")
	check("2,001字", s, steeringLane, strings.Repeat("字", 2001), SteerLong)
	s.entries = append(s.entries, domain.NewBootedEntry(5, false).WithEngineVersion(""))
	check("前の版のランナー", s, steeringLane, "指定", SteerOldRunner)
	s.entries = append(s.entries, domain.NewBootedEntry(6, true))
	check("今の版で起き直した", s, steeringLane, "指定", "")
	for n := 0; n < 19; n++ {
		s.steer("指定")
	}
	check("19件の後", s, steeringLane, "指定", "")
	s.steer("指定")
	check("20件の後", s, steeringLane, "指定", SteerFull)

	s = steeringAdopted(t)
	s.issue(domain.StepReview, "")
	check("レビューの途中", s, steeringLane, "指定", "")
	s = steeringAdopted(t)
	s.issue(domain.StepPublish, "")
	check("公開の途中", s, steeringLane, "指定", SteerPublishing)
	s = steeringAdopted(t)
	s.run(domain.StepPublish, "", domain.GatePass, result.Step{Publish: &result.Publish{State: "draft"}})
	check("PR が出た後", s, steeringLane, "指定", SteerClosed)
	s = steeringAdopted(t)
	s.run(domain.StepPublish, "", domain.GateRedo, result.Step{Publish: &result.Publish{State: "draft"}})
	check("公開をやり直す前", s, steeringLane, "指定", "")
	s.run(domain.StepPublish, "", domain.GateRedo, result.Step{Publish: &result.Publish{State: "open"}})
	check("人が draft を外した後", s, steeringLane, "指定", SteerClosed)
}
