//declscope:namespace redesign

package step_test

import (
	"slices"
	"strconv"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const redesignLane = "r1/t"

type redesignOpen struct {
	start    step.Start
	token    int64
	declared []string
}

type redesignSim struct {
	entries  []domain.Entry
	readings map[string]progress.Reading
	rec      domain.Record
	at       domain.Instant
	designs  int
	waited   bool
	open     []redesignOpen
}

func (s *redesignSim) add(r *rapid.T, e domain.Entry) {
	next, err := s.rec.Apply(e)
	if err != nil {
		r.Fatalf("記録が %s（%s）を受け付けない: %v", e.Kind(), e.Lane(), err)
	}
	s.rec, s.entries = next, append(s.entries, e)
}

func (s *redesignSim) stamp(lane string, token int64) domain.Stamp {
	s.at += 1000
	return domain.NewStamp(s.at, 1, lane, token)
}

func (s *redesignSim) fold() progress.Progress {
	return progress.FoldWith(s.entries, func(e domain.Entry) progress.Reading {
		return s.readings[e.Lane()+"#"+strconv.FormatInt(e.Token(), 10)]
	})
}

func (s *redesignSim) lanes(lane string) (bool, bool) {
	l := s.rec.Lane(lane)
	return l.State() == domain.Pending && !l.Open(), l.State() == domain.Escalated
}

func (s *redesignSim) theme() progress.Theme {
	t, _ := s.fold().Theme(1, "t")
	return t
}

func (s *redesignSim) start(r *rapid.T, st step.Start) {
	slice := st.Run().Target().Slice()
	if st.Run().Step() == domain.StepDesign && len(s.open) > 0 {
		r.Fatalf("スライス %s の実行中に設計を始めた", s.open[0].start.Lane())
	}
	token := s.rec.Lane(st.Lane()).Token() + 1
	s.add(r, domain.NewIssuedEntry(s.stamp(st.Lane(), token), st.Run(), s.at+1))
	files, _ := s.theme().SliceFiles(slice)
	s.open = append(s.open, redesignOpen{start: st, token: token, declared: files})
}

// WHY: 取り込んでいない id を別の files で使い直す設計を混ぜないと、古い宣言で走る実行との食い違いが出ない
func (s *redesignSim) plan(r *rapid.T) []progress.Slice {
	s.designs++
	t, version := s.theme(), "v"+strconv.Itoa(s.designs)
	ids := []string{"a", "b", "c"}[:rapid.IntRange(1, 3).Draw(r, "slices")]
	plan := make([]progress.Slice, 0, len(ids))
	for _, id := range ids {
		if t.SliceUsed(id) {
			id += version
		}
		plan = append(plan, progress.NewSlice(id, nil, []string{id + version}))
	}
	return plan
}

func (s *redesignSim) end(r *rapid.T, at int) {
	o := s.open[at]
	s.open = slices.Delete(s.open, at, at+1)
	run, lane := o.start.Run(), o.start.Lane()
	switch rapid.IntRange(0, 9).Draw(r, "end") {
	case 0:
		s.add(r, domain.NewReapedEntry(s.stamp(lane, o.token), run, domain.LeaseExpired, false))
		return
	case 1:
		s.add(r, domain.NewDeferredEntry(s.stamp(lane, o.token), run, domain.UsageLimit, s.at+1))
		s.add(r, domain.NewWokeEntry(s.stamp(lane, 0)))
		return
	}
	var facts step.Facts
	var reading progress.Reading
	if run.Step() == domain.StepDesign {
		plan := s.plan(r)
		facts, reading = step.NewDesignFacts(nil, 0, plan, false), progress.NewDesignReading(plan, []string{"c1"})
	} else {
		if now, _ := s.theme().SliceFiles(run.Target().Slice()); !slices.Equal(now, o.declared) {
			r.Fatalf("%s の実行中に、宣言が %v から %v に替わった", lane, o.declared, now)
		}
		facts = step.NewImplementFacts(1, o.declared, true, 0, rapid.IntRange(0, 2).Draw(r, "defect") == 2)
	}
	if rapid.IntRange(0, 9).Draw(r, "ask") == 9 {
		facts = facts.WithQuestions(1)
	}
	v := step.Judge(run, s.fold(), facts)
	s.readings[lane+"#"+strconv.FormatInt(o.token, 10)] = reading
	e, err := domain.NewJudgedEntry(s.stamp(lane, o.token), run, v.Decision(), v.Closes(), "{}")
	if err != nil {
		r.Fatal(err)
	}
	s.add(r, e)
	s.waited = s.waited || v.Decision() == domain.GateBack && len(s.open) > 0
	if v.Decision() == domain.GateAsk && rapid.Bool().Draw(r, "answered") {
		s.add(r, domain.NewAnsweredEntry(s.stamp(lane, 0), "{}"))
	}
}

// WHY: 実行中のスライスが残るうちに設計をやり直すと、その申告が届かず、古い宣言の変更がテーマに残る
func TestTheRedesignStartsOnlyAfterTheRunningSlicesEndAndIsNeverForgotten(t *testing.T) {
	waited, redesigned := 0, 0
	rapid.Check(t, func(r *rapid.T) {
		s := &redesignSim{readings: map[string]progress.Reading{"r1#1": progress.NewIntakeReading([]progress.Adopted{progress.NewAdopted("t", "ai")})}, rec: domain.NewRecord()}
		s.add(r, domain.NewLoopStartedEntry(1, "test", "digest", 1))
		intake := domain.NewRun(domain.StepIntake, domain.NewTarget("", ""), 1)
		s.add(r, domain.NewIssuedEntry(s.stamp("r1", 1), intake, s.at+1))
		passed, err := domain.NewJudgedEntry(s.stamp("r1", 1), intake, domain.GatePass, false, "{}")
		if err != nil {
			r.Fatal(err)
		}
		s.add(r, passed)
		for i := 0; i < 80; i++ {
			p := s.fold()
			starts := slices.DeleteFunc(step.Next(p, s.lanes), func(st step.Start) bool {
				return st.Run().Step() != domain.StepDesign && st.Run().Target().Slice() == ""
			})
			if len(starts)+len(s.open) == 0 {
				stuck := !s.theme().Designed()
				for _, st := range step.Survey(p, s.lanes) {
					stuck = stuck && st.State() != step.StateAsking && st.State() != step.StateStopped
				}
				if stuck {
					r.Fatal("実行中の物も答え待ちも上限も無いのに、設計が始まらない")
				}
				break
			}
			if at := rapid.IntRange(0, len(starts)+len(s.open)-1).Draw(r, "turn"); at < len(starts) {
				s.start(r, starts[at])
			} else {
				s.end(r, at-len(starts))
			}
		}
		if s.waited {
			waited++
			if s.designs > 1 {
				redesigned++
			}
		}
	})
	t.Logf("実行中のスライスを残して戻した並び %d・その後に設計し直した並び %d", waited, redesigned)
	if redesigned == 0 && !t.Failed() {
		t.Fatalf("%s で、待ってから設計し直す並びが1つも出ず、何も確かめていない", redesignLane)
	}
}
