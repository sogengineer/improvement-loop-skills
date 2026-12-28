//declscope:namespace steering

package step_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	steeringLane = "r1/t"
	steeringTree = "w1"
)

type steeringRun struct {
	step   domain.StepID
	issued int
	ended  int
	met    []string
}

// WHY: 進みの畳みの値を使うと、取り込みの数え方の誤りを見逃すので、試験の側で別に持つ
type steeringShadow struct {
	designed bool
	done     map[string]bool
	fix      bool
	dirty    bool
	reviewed bool
	accepted bool
}

type steeringSim struct {
	entries  []domain.Entry
	readings map[string]progress.Reading
	rec      domain.Record
	at       domain.Instant
	steers   []int
	passes   []steeringRun
	fixes    int
	designs  int
	shadow   steeringShadow
}

func steeringNew(r *rapid.T) *steeringSim {
	s := &steeringSim{readings: map[string]progress.Reading{}, rec: domain.NewRecord()}
	run := domain.NewRun(domain.StepIntake, domain.NewTarget("", ""), 1)
	s.add(r, domain.NewLoopStartedEntry(1, "test", "digest", 1))
	s.add(r, domain.NewIssuedEntry(s.stamp("r1", 1), run, s.at+1))
	s.readings["r1#1"] = progress.NewIntakeReading([]progress.Adopted{progress.NewAdopted("t", "human")})
	s.add(r, steeringJudged(r, s.stamp("r1", 1), run, domain.GatePass, false))
	return s
}

func steeringJudged(r *rapid.T, stamp domain.Stamp, run domain.Run, d domain.GateDecision, closes bool) domain.Entry {
	e, err := domain.NewJudgedEntry(stamp, run, d, closes, "{}")
	if err != nil {
		r.Fatal(err)
	}
	return e
}

func (s *steeringSim) stamp(lane string, token int64) domain.Stamp {
	s.at += 1000
	return domain.NewStamp(s.at, 1, lane, token)
}

func (s *steeringSim) try(e domain.Entry) bool {
	next, err := s.rec.Apply(e)
	if err != nil {
		return false
	}
	s.rec, s.entries = next, append(s.entries, e)
	return true
}

func (s *steeringSim) add(r *rapid.T, e domain.Entry) {
	if !s.try(e) {
		r.Fatalf("記録が %s（%s）を受け付けない", e.Kind(), e.Lane())
	}
}

func (s *steeringSim) fold() progress.Progress {
	return progress.FoldWith(s.entries, func(e domain.Entry) progress.Reading {
		return s.readings[e.Lane()+"#"+strconv.FormatInt(e.Token(), 10)]
	})
}

func (s *steeringSim) lanes(lane string) (bool, bool) {
	l := s.rec.Lane(lane)
	return l.State() == domain.Pending && !l.Open(), l.State() == domain.Escalated
}

func (s *steeringSim) arrive(r *rapid.T, most int) {
	if len(s.steers) < most && rapid.IntRange(0, 9).Draw(r, "steer") >= 8 {
		if s.try(domain.NewSteeredEntry(s.stamp(steeringLane, 0), "指定")) {
			s.steers = append(s.steers, len(s.entries))
		}
	}
}

func (s *steeringSim) facts(r *rapid.T, run domain.Run, p progress.Progress) (step.Facts, progress.Reading) {
	well := rapid.IntRange(0, 9).Draw(r, "well") != 7
	switch run.Step() {
	case domain.StepDesign:
		s.designs++
		plan := make([]progress.Slice, 0, 2)
		for i := rapid.IntRange(1, 2).Draw(r, "slices"); i > 0; i-- {
			name := "s" + strconv.Itoa(i) + "v" + strconv.Itoa(s.designs)
			plan = append(plan, progress.NewSlice(name, nil, []string{name}))
		}
		return step.NewDesignFacts(nil, 0, plan, !well), progress.NewDesignReading(plan, []string{"c1"})
	case domain.StepImplement:
		commits := rapid.IntRange(0, 3).Draw(r, "commits") % 3
		return step.NewImplementFacts(commits, nil, well, 0, rapid.IntRange(0, 9).Draw(r, "defect") == 9), progress.NewImplementReading(commits)
	case domain.StepCheck:
		return step.NewCheckFacts(well, steeringTree), progress.NewTreeReading(steeringTree)
	case domain.StepReview:
		return step.NewReviewFacts(0, rapid.IntRange(0, 4).Draw(r, "medium")/4), progress.Reading{}
	case domain.StepAccept:
		met := []string{"c1"}
		if t, _ := p.Theme(1, "t"); well {
			for n := 1; n <= t.Steers(); n++ {
				met = append(met, "steer-"+strconv.Itoa(n))
			}
		}
		s.passes[len(s.passes)-1].met = met
		return step.NewAcceptFacts(met, 0), progress.Reading{}
	}
	return step.NewPublishFacts("draft", true, steeringTree, "", !well), progress.NewPublishReading(steeringTree, "m1", "draft")
}

func (s *steeringSim) turn(r *rapid.T, st step.Start, most int) {
	run, token := st.Run(), s.rec.Lane(st.Lane()).Token()+1
	s.arrive(r, most)
	if !s.try(domain.NewIssuedEntry(s.stamp(st.Lane(), token), run, s.at+1)) {
		if run.Step() != domain.StepPublish || len(s.steers) == 0 {
			r.Fatalf("%s の %s の起動が断られた", st.Lane(), run.Step())
		}
		return
	}
	issued, fixing := len(s.entries), s.shadow.fix
	if run.Step() == domain.StepPublish {
		s.checkPublish(r, issued)
	}
	s.arrive(r, most)
	if rapid.IntRange(0, 9).Draw(r, "end") == 9 {
		s.add(r, domain.NewReapedEntry(s.stamp(st.Lane(), token), run, domain.NoReply, false))
		return
	}
	p := s.fold()
	s.passes = append(s.passes, steeringRun{step: run.Step(), issued: issued})
	facts, reading := s.facts(r, run, p)
	v := step.Judge(run, p, facts)
	s.readings[st.Lane()+"#"+strconv.FormatInt(token, 10)] = reading
	s.add(r, steeringJudged(r, s.stamp(st.Lane(), token), run, v.Decision(), v.Closes()))
	slice := run.Target().Slice()
	s.shadow.end(run.Step(), slice, v.Decision(), reading)
	if v.Decision() != domain.GatePass || slice != "" {
		s.passes = s.passes[:len(s.passes)-1]
	} else {
		s.passes[len(s.passes)-1].ended = len(s.entries)
	}
	switch {
	case run.Step() != domain.StepImplement || v.Decision() != domain.GatePass:
	case slice != "" && reading.Commits() == 0:
		r.Fatalf("コミットの無いスライス %s が通った", slice)
	case slice == "" && !fixing:
		s.fixes++
	}
	if s.fixes > len(s.steers) {
		r.Fatalf("追加の指定の直しが %d 回通った（届いた指定は %d 件）", s.fixes, len(s.steers))
	}
}

func (s *steeringSim) checkPublish(r *rapid.T, now int) {
	for n, arrived := range s.steers {
		id := "steer-" + strconv.Itoa(n+1)
		if !slices.ContainsFunc(s.passes, func(took steeringRun) bool {
			after := func(want domain.StepID, met string) bool {
				return slices.ContainsFunc(s.passes, func(v steeringRun) bool {
					return v.step == want && v.issued > took.ended && (met == "" || slices.Contains(v.met, met))
				})
			}
			return (took.step == domain.StepDesign || took.step == domain.StepImplement) && took.issued > arrived &&
				after(domain.StepReview, "") && after(domain.StepAccept, id)
		}) {
			r.Fatalf("%s（%d 行目に届いた）を取り込んでレビューと受け入れを通す前に、%d 行目で公開を起動した", id, arrived, now)
		}
	}
}

func (h *steeringShadow) end(id domain.StepID, slice string, d domain.GateDecision, rd progress.Reading) {
	switch {
	case d == domain.GateBack && id == domain.StepImplement:
		*h = steeringShadow{dirty: h.dirty, done: h.done}
	case d == domain.GateBack:
		h.fix = true
		h.reviewed = h.reviewed && id != domain.StepReview
		h.accepted = h.accepted && id != domain.StepReview && id != domain.StepAccept
	case d != domain.GatePass:
	case id == domain.StepDesign:
		h.designed, h.done = true, map[string]bool{}
		for _, s := range rd.Slices() {
			h.done[s.ID()] = false
		}
	case id == domain.StepImplement:
		if slice != "" {
			h.done[slice] = true
		}
		h.fix, h.dirty = h.fix && slice != "", true
		h.reviewed, h.accepted = h.reviewed && rd.Commits() == 0, h.accepted && rd.Commits() == 0
	case id == domain.StepCheck:
		h.dirty = false
	case id == domain.StepReview:
		h.reviewed, h.accepted = true, false
	case id == domain.StepAccept:
		h.accepted = true
	}
}

func (h *steeringShadow) waiting() bool {
	for _, done := range h.done {
		if !done {
			return true
		}
	}
	return false
}

func (h *steeringShadow) next() domain.StepID {
	switch {
	case !h.designed:
		return domain.StepDesign
	case h.waiting():
		return ""
	case h.fix:
		return domain.StepImplement
	case h.dirty:
		return domain.StepCheck
	case !h.reviewed:
		return domain.StepReview
	case !h.accepted:
		return domain.StepAccept
	}
	return domain.StepPublish
}

func steeringWalk(r *rapid.T, most int, each func(*steeringSim, []step.Status)) (published bool) {
	s := steeringNew(r)
	for i := 0; i < 80 && s.rec.Lane(steeringLane).State() != domain.Closed; i++ {
		s.arrive(r, most)
		p := s.fold()
		each(s, step.Survey(p, s.lanes))
		starts := slices.DeleteFunc(step.Next(p, s.lanes), func(st step.Start) bool { return st.Lane() == "r1" })
		if len(starts) == 0 {
			return false
		}
		s.turn(r, rapid.SampledFrom(starts).Draw(r, "start"), most)
	}
	return s.rec.Lane(steeringLane).State() == domain.Closed
}

// WHY: 1回分の引き数では、直している間に届く並びや、戻された直しがまれにしか出ず、誤りを見逃すことがある
func steeringCheck(t *testing.T, walk func(*rapid.T)) {
	t.Helper()
	for i := 0; i < 4; i++ {
		rapid.Check(t, walk)
	}
}

func TestEverySteeringIsTakenReviewedAndAcceptedBeforePublish(t *testing.T) {
	published, steered := 0, false
	steeringCheck(t, func(r *rapid.T) {
		if steeringWalk(r, 3, func(s *steeringSim, _ []step.Status) { steered = len(s.steers) > 0 }) && steered {
			published++
		}
	})
	t.Logf("指定が届いて公開まで進んだ並び: %d", published)
	if published == 0 && !t.Failed() {
		t.Fatal("指定の届く並びが1度も公開まで進まず、公開の前の確かめが何も見ていない")
	}
}

func TestSteeringFixesNeverOutnumberTheSteeringThatArrived(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		steeringWalk(r, 3, func(s *steeringSim, _ []step.Status) {
			if s.fixes > len(s.steers) {
				r.Fatalf("追加の指定の直しが %d 回通った（届いた指定は %d 件）", s.fixes, len(s.steers))
			}
		})
	})
}

func (s *steeringSim) unsteered(p progress.Progress, lane string) (step.State, domain.StepID) {
	id := s.shadow.next()
	if slice, ok := strings.CutPrefix(lane, steeringLane+"/"); ok {
		switch id = domain.StepImplement; {
		case s.shadow.done[slice]:
			return step.StateClosed, ""
		case !s.shadow.designed:
			return step.StateBlocked, ""
		}
	}
	for _, row := range step.Table() {
		if row.ID() == id && p.Lane(lane).Attempts(id) >= row.Tries() {
			return step.StateStopped, ""
		} else if row.ID() == id {
			return step.StateReady, id
		}
	}
	return step.StateBlocked, ""
}

// WHY: 起動できる物のステップだけを比べると、起動できるはずの物が待ちに替わった誤りを見逃す
func TestARecordWithoutSteeringIsSurveyedAsBefore(t *testing.T) {
	steeringCheck(t, func(r *rapid.T) {
		steeringWalk(r, 0, func(s *steeringSim, statuses []step.Status) {
			p, left := s.fold(), map[string]bool{steeringLane: true}
			for slice := range s.shadow.done {
				left[steeringLane+"/"+slice] = true
			}
			for _, st := range statuses {
				if st.Lane() == "r1" {
					continue
				}
				if !left[st.Lane()] {
					r.Fatalf("今の計画に無いか、2度並んだレーン: %s", st.Lane())
				}
				delete(left, st.Lane())
				if state, id := s.unsteered(p, st.Lane()); st.State() != state || st.Start().Run().Step() != id {
					r.Fatalf("%s が %s %s（指定の無い決め方では %s %s）", st.Lane(), st.State(), st.Start().Run().Step(), state, id)
				}
			}
			if len(left) > 0 {
				r.Fatalf("並ばないレーン: %v", left)
			}
			if theme, _ := p.Theme(1, "t"); s.shadow.designed && !slices.Equal(theme.Criteria(), []string{"c1"}) {
				r.Fatalf("指定が無いのに条件が増えた: %v", theme.Criteria())
			}
		})
	})
}

func steeringPass(t *testing.T, lane string, token int64, run domain.Run) (domain.Entry, domain.Entry) {
	t.Helper()
	stamp := domain.NewStamp(domain.Instant(token), 1, lane, token)
	judged, err := domain.NewJudgedEntry(stamp, run, domain.GatePass, run.Target().Slice() != "", "{}")
	if err != nil {
		t.Fatal(err)
	}
	return domain.NewIssuedEntry(stamp, run, 9), judged
}

// WHY: 乱数の並びでは、条件の足りない受け入れが通る組がまれにしか出ず、条件の漏れを見逃すことがある
func TestOnlyTheSteeringAStartedRunSawBecomesACriterion(t *testing.T) {
	plan := progress.NewDesignReading([]progress.Slice{progress.NewSlice("s1", nil, []string{"x"})}, []string{"c1"})
	readings := map[int64]progress.Reading{1: progress.NewIntakeReading([]progress.Adopted{progress.NewAdopted("t", "human")}), 2: plan}
	for n := 0; n < 81; n++ {
		var entries []domain.Entry
		arrive := func(count int) {
			for ; count > 0; count-- {
				entries = append(entries, domain.NewSteeredEntry(domain.NewStamp(9, 1, steeringLane, 0), "指定"))
			}
		}
		run := func(lane string, token int64, id domain.StepID, theme, slice string, before, during int) {
			issued, judged := steeringPass(t, lane, token, domain.NewRun(id, domain.NewTarget(theme, slice), 1))
			arrive(before)
			entries = append(entries, issued)
			arrive(during)
			entries = append(entries, judged)
		}
		check := func(seen, left int) {
			got, _ := progress.FoldWith(entries, func(e domain.Entry) progress.Reading { return readings[e.Token()] }).Theme(1, "t")
			want := []string{"c1"}
			for i := 1; i <= seen; i++ {
				want = append(want, "steer-"+strconv.Itoa(i))
			}
			if !slices.Equal(got.Criteria(), want) || got.Steers() != seen+left || got.Steered() != (left > 0) {
				t.Fatalf("%d 通り目: 条件 %v・届いた数 %d（欲しいのは %v・%d）", n, got.Criteria(), got.Steers(), want, seen+left)
			}
		}
		first, designing, between, fixing := n%3, n/3%3, n/9%3, n/27
		run("r1", 1, domain.StepIntake, "", "", 0, 0)
		run(steeringLane, 2, domain.StepDesign, "t", "", first, designing)
		check(first, designing)
		run(steeringLane+"/s1", 3, domain.StepImplement, "t", "s1", 0, 0)
		check(first, designing)
		run(steeringLane, 4, domain.StepImplement, "t", "", between, fixing)
		check(first+designing+between, fixing)
	}
}

func TestAnEmptySteeringFixStillClearsTheEarlierPasses(t *testing.T) {
	var entries []domain.Entry
	readings := map[int64]progress.Reading{2: progress.NewDesignReading([]progress.Slice{progress.NewSlice("s1", nil, []string{"x"})}, []string{"c1"})}
	token := int64(1)
	run := func(id domain.StepID, slice string) {
		token++
		lane := steeringLane
		if slice != "" {
			lane += "/" + slice
		}
		issued, judged := steeringPass(t, lane, token, domain.NewRun(id, domain.NewTarget("t", slice), 1))
		entries = append(entries, issued, judged)
	}
	theme := func() progress.Theme {
		p, _ := progress.FoldWith(entries, func(e domain.Entry) progress.Reading { return readings[e.Token()] }).Theme(1, "t")
		return p
	}
	run(domain.StepDesign, "")
	run(domain.StepImplement, "s1")
	run(domain.StepCheck, "")
	run(domain.StepReview, "")
	run(domain.StepAccept, "")
	entries = append(entries, domain.NewSteeredEntry(domain.NewStamp(9, 1, steeringLane, 0), "指定"))
	if got := theme(); !got.Steered() || !got.Passed(domain.StepAccept) || len(got.Criteria()) != 1 {
		t.Fatalf("届いただけで進み具合が変わった: %+v", got)
	}
	run(domain.StepImplement, "")
	got := theme()
	if got.Steered() || got.Passed(domain.StepReview) || got.Passed(domain.StepAccept) || !got.TreeChanged() {
		t.Fatalf("コミットの無い直しの後に、前の合格が残った: %+v", got)
	}
	if want := []string{"c1", "steer-1"}; !slices.Equal(got.Criteria(), want) {
		t.Fatalf("条件 %v（欲しいのは %v）", got.Criteria(), want)
	}
}
