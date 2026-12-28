package step_test

import (
	"fmt"
	"strconv"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type loopSim struct {
	entries   []domain.Entry
	readings  map[string]progress.Reading
	escalated map[string]bool
	misses    map[string]int
	dirty     map[string]bool
	tree      string
	designs   int
	overrun   string
	token     int64
	at        domain.Instant
}

func newLoopSim(rounds int) *loopSim {
	return &loopSim{
		entries:  []domain.Entry{domain.NewLoopStartedEntry(1, "test", "digest", rounds)},
		readings: map[string]progress.Reading{}, escalated: map[string]bool{}, misses: map[string]int{}, dirty: map[string]bool{},
	}
}

func (s *loopSim) read(e domain.Entry) progress.Reading {
	return s.readings[e.Lane()+"#"+strconv.FormatInt(e.Token(), 10)]
}

func (s *loopSim) lanes(lane string) (bool, bool) {
	return !s.escalated[lane], s.escalated[lane]
}

func (s *loopSim) fold() progress.Progress {
	return progress.FoldWith(s.entries, s.read)
}

func (s *loopSim) stamp(round int, lane string) domain.Stamp {
	s.at += 1000
	return domain.NewStamp(s.at, round, lane, s.token)
}

func simThemeKey(st step.Start) string {
	return progress.ThemeLane(st.Round(), st.Run().Target().Theme())
}

func simMissKey(lane string, id domain.StepID) string { return lane + "|" + string(id) }

// WHY: 進みの畳みの数えを使うと、数え方の誤りを見逃すので、試験の側で別に数える
func (s *loopSim) countEnd(st step.Start, d domain.GateDecision, recorded bool) {
	key := simMissKey(st.Lane(), st.Run().Step())
	switch {
	case recorded && d == domain.GatePass:
		delete(s.misses, key)
	case !recorded || d == domain.GateRedo || d == domain.GateBack:
		s.misses[key]++
		tries := step.Table()[simStepIndex(st.Run().Step())].Tries()
		if s.misses[key] > tries {
			s.overrun = key
		}
		if st.Run().Attempt() >= tries {
			s.escalated[st.Lane()] = true
		}
	}
}

func simStepIndex(id domain.StepID) int {
	for i, r := range step.Table() {
		if r.ID() == id {
			return i
		}
	}
	return -1
}

func (s *loopSim) reading(r *rapid.T, id domain.StepID) progress.Reading {
	switch id {
	case domain.StepIntake:
		var themes []progress.Adopted
		for i := rapid.IntRange(0, 2).Draw(r, "themes"); i > 0; i-- {
			themes = append(themes, progress.NewAdopted("t"+strconv.Itoa(i), rapid.SampledFrom([]string{"human", "ai"}).Draw(r, "source")))
		}
		return progress.NewIntakeReading(themes)
	case domain.StepDesign:
		// WHY: 前の設計で取り込んだスライスの id は通過判定が断るので、設計ごとに新しい id にする
		s.designs++
		id := func(i int) string { return "s" + strconv.Itoa(i) + "v" + strconv.Itoa(s.designs) }
		var slices []progress.Slice
		n := rapid.IntRange(1, 3).Draw(r, "slices")
		for i := 0; i < n; i++ {
			var needs []string
			if i > 0 && rapid.Bool().Draw(r, "needs") {
				needs = []string{id(i - 1)}
			}
			slices = append(slices, progress.NewSlice(id(i), needs, []string{"f" + strconv.Itoa(i)}))
		}
		return progress.NewDesignReading(slices, nil)
	case domain.StepImplement:
		return progress.NewImplementReading(rapid.IntRange(0, 1).Draw(r, "commits"))
	case domain.StepPublish:
		s.tree = rapid.SampledFrom([]string{"same", "moved"}).Draw(r, "tree")
		return progress.NewTreeReading(s.tree)
	}
	return progress.Reading{}
}

// WHY: 進みの畳みは実行の終わりで同じ番号の check_ran を引くので、check_ran を先に書く
func (s *loopSim) run(r *rapid.T, st step.Start) {
	s.token++
	run := st.Run()
	s.entries = append(s.entries, domain.NewIssuedEntry(s.stamp(st.Round(), st.Lane()), run, s.at+1))
	switch rapid.IntRange(0, 9).Draw(r, "end") {
	case 0:
		s.entries = append(s.entries, domain.NewReapedEntry(s.stamp(st.Round(), st.Lane()), run, domain.NoReply, false))
		s.countEnd(st, "", false)
		return
	case 1:
		s.entries = append(s.entries, domain.NewDeferredEntry(s.stamp(st.Round(), st.Lane()), run, domain.UsageLimit, s.at+1),
			domain.NewWokeEntry(s.stamp(st.Round(), st.Lane())))
		return
	}
	choices := []domain.GateDecision{domain.GatePass, domain.GatePass, domain.GatePass, domain.GateRedo, domain.GateAsk}
	if step.Table()[simStepIndex(run.Step())].Back() != "" {
		choices = append(choices, domain.GateBack)
	}
	if rapid.IntRange(0, 19).Draw(r, "abandon") == 0 {
		choices = []domain.GateDecision{domain.GateAbandon}
	}
	d := rapid.SampledFrom(choices).Draw(r, "decision")
	s.judged(r, st, d)
}

func (s *loopSim) judged(r *rapid.T, st step.Start, d domain.GateDecision) {
	run := st.Run()
	rd := s.reading(r, st.Run().Step())
	s.readings[st.Lane()+"#"+strconv.FormatInt(s.token, 10)] = rd
	if run.Step() == domain.StepCheck {
		s.entries = append(s.entries, domain.NewCheckRanEntry(s.stamp(st.Round(), st.Lane()), "go", "same", d == domain.GatePass, 1, ""))
	}
	closes := run.Step() == domain.StepPublish || run.Step() == domain.StepRetro ||
		(run.Step() == domain.StepImplement && run.Target().Slice() != "")
	e, err := domain.NewJudgedEntry(s.stamp(st.Round(), st.Lane()), run, d, closes, "{}")
	if err != nil {
		r.Fatalf("行を作れない: %v", err)
	}
	s.entries = append(s.entries, e)
	if d == domain.GateAsk && rapid.Bool().Draw(r, "answer") {
		s.entries = append(s.entries, domain.NewAnsweredEntry(s.stamp(st.Round(), st.Lane()), "{}"))
	}
	s.countEnd(st, d, true)
	s.markTree(st, d)
}

// WHY: 進みの畳みの値を使うと、木の変化の扱いの誤りを見逃すので、試験の側で別に持つ
func (s *loopSim) markTree(st step.Start, d domain.GateDecision) {
	key := simThemeKey(st)
	switch st.Run().Step() {
	case domain.StepImplement:
		s.dirty[key] = s.dirty[key] || d == domain.GatePass
	case domain.StepCheck:
		s.dirty[key] = s.dirty[key] && d != domain.GatePass
	case domain.StepPublish:
		s.dirty[key] = s.dirty[key] || s.tree != "same"
	}
}

func simCheckSurvey(r *rapid.T, sim *loopSim, p progress.Progress) {
	seen := map[string]bool{}
	for _, st := range step.Survey(p, sim.lanes) {
		if seen[st.Lane()] {
			r.Fatalf("レーン %s の今が2つある", st.Lane())
		}
		seen[st.Lane()] = true
		if (st.State() == step.StateReady) != (st.Start().Lane() == st.Lane()) {
			r.Fatalf("レーン %s: 起こせる（%s）と、起こす実行の有無が合わない", st.Lane(), st.State())
		}
		run := st.Start().Run()
		if st.State() == step.StateReady && sim.misses[simMissKey(st.Lane(), run.Step())] >= step.Table()[simStepIndex(run.Step())].Tries() {
			r.Fatalf("レーン %s: %s の試行の上限の後も起こせるとした", st.Lane(), run.Step())
		}
	}
}

func simCheckStarts(r *rapid.T, sim *loopSim, starts []step.Start) {
	lanes := map[string]bool{}
	for _, st := range starts {
		if lanes[st.Lane()] {
			r.Fatalf("同じレーン %s に2つの実行", st.Lane())
		}
		lanes[st.Lane()] = true
		row := step.Table()[simStepIndex(st.Run().Step())]
		if st.Run().Attempt() > row.Tries() || sim.misses[simMissKey(st.Lane(), st.Run().Step())] >= row.Tries() {
			r.Fatalf("%s の %s を試行の上限の後に起こした（試行 %d）", st.Lane(), st.Run().Step(), st.Run().Attempt())
		}
		if st.Run().Step() == domain.StepCheck && !sim.dirty[simThemeKey(st)] {
			r.Fatalf("%s: 木が変わっていないのに検査に入った", st.Lane())
		}
	}
}

func simCheckHalt(r *rapid.T, sim *loopSim, p progress.Progress) {
	statuses := step.Survey(p, sim.lanes)
	for _, st := range statuses {
		if _, escalated := sim.lanes(st.Lane()); escalated || st.State() == step.StateAsking || st.State() == step.StateStopped {
			return
		}
	}
	if len(statuses) > 0 {
		r.Fatalf("起こせる実行が無いのに、答え待ちも上限も無い: %v", statuses)
	}
}

func TestNextDecidesOneStepPerLane(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		sim := newLoopSim(rapid.IntRange(1, 2).Draw(r, "rounds"))
		for i := 0; i < 200; i++ {
			p := sim.fold()
			if sim.overrun != "" {
				r.Fatalf("%s: 通らない終わりが試行の上限を超えた（戻る道が止まらない）", sim.overrun)
			}
			simCheckSurvey(r, sim, p)
			starts := step.Next(p, sim.lanes)
			simCheckStarts(r, sim, starts)
			if len(starts) == 0 {
				simCheckHalt(r, sim, p)
				return
			}
			sim.run(r, rapid.SampledFrom(starts).Draw(r, "start"))
		}
	})
}

func TestNextReachesRetroWhenEveryGatePasses(t *testing.T) {
	sim := newLoopSim(2)
	r := func(st step.Start) progress.Reading {
		switch st.Run().Step() {
		case domain.StepIntake:
			return progress.NewIntakeReading([]progress.Adopted{progress.NewAdopted("a", "human"), progress.NewAdopted("b", "ai")})
		case domain.StepDesign:
			return progress.NewDesignReading([]progress.Slice{progress.NewSlice("s1", nil, []string{"x"}),
				progress.NewSlice("s2", []string{"s1"}, []string{"y"})}, nil)
		}
		return progress.Reading{}
	}
	var seen []string
	for i := 0; i < 100; i++ {
		starts := step.Next(sim.fold(), sim.lanes)
		if len(starts) == 0 {
			break
		}
		st := starts[0]
		seen = append(seen, st.Lane()+":"+string(st.Run().Step()))
		sim.token++
		sim.entries = append(sim.entries, domain.NewIssuedEntry(sim.stamp(st.Round(), st.Lane()), st.Run(), sim.at+1))
		sim.readings[st.Lane()+"#"+strconv.FormatInt(sim.token, 10)] = r(st)
		if st.Run().Step() == domain.StepCheck {
			sim.entries = append(sim.entries, domain.NewCheckRanEntry(sim.stamp(st.Round(), st.Lane()), "go", "", true, 1, ""))
		}
		run := st.Run()
		closes := run.Step() == domain.StepPublish || run.Step() == domain.StepRetro || run.Target().Slice() != ""
		e, err := domain.NewJudgedEntry(sim.stamp(st.Round(), st.Lane()), run, domain.GatePass, closes, "{}")
		if err != nil {
			t.Fatal(err)
		}
		sim.entries = append(sim.entries, e)
	}
	want := []string{"r1:intake", "r1/a:design", "r1/a/s1:implement", "r1/a/s2:implement", "r1/a:check", "r1/a:review",
		"r1/a:accept", "r1/a:publish", "r1/b:design"}
	if fmt.Sprint(seen[:len(want)]) != fmt.Sprint(want) {
		t.Fatalf("順が違う:\n got %v\nwant %v", seen[:len(want)], want)
	}
	if last := seen[len(seen)-1]; last != "r2:retro" {
		t.Fatalf("最後が周2を閉じるステップでない: %v", seen)
	}
	if !sim.fold().Round(2).Closed() {
		t.Fatal("周2が閉じていない")
	}
}

func simAnyEntry(r *rapid.T, at domain.Instant) domain.Entry {
	theme := rapid.SampledFrom([]string{"", "t1", "t2"}).Draw(r, "theme")
	sliceID := ""
	if theme != "" {
		sliceID = rapid.SampledFrom([]string{"", "s0", "s1"}).Draw(r, "slice")
	}
	round := rapid.IntRange(1, 2).Draw(r, "round")
	lane := progress.RoundLane(round)
	if theme != "" {
		lane = progress.ThemeLane(round, theme)
	}
	if len(sliceID) > 0 {
		lane = progress.SliceLane(round, theme, sliceID)
	}
	stamp := domain.NewStamp(at, round, lane, 1)
	run := domain.NewRun(rapid.SampledFrom(domain.StepIDs()).Draw(r, "step"), domain.NewTarget(theme, sliceID), 1)
	switch rapid.IntRange(0, 5).Draw(r, "kind") {
	case 0:
		return domain.NewReapedEntry(stamp, run, domain.LeaseExpired, false)
	case 1:
		return domain.NewAnsweredEntry(stamp, "{}")
	case 2:
		return domain.NewInstructionEntry(stamp, rapid.SampledFrom(domain.Instructions()).Draw(r, "instruction"))
	case 3:
		return domain.NewCheckRanEntry(stamp, "go", rapid.SampledFrom([]string{"w1", "w2"}).Draw(r, "tree"), true, 1, "")
	}
	e, err := domain.NewJudgedEntry(stamp, run, rapid.SampledFrom(domain.GateDecisions()).Draw(r, "decision"), rapid.Bool().Draw(r, "closes"), "{}")
	if err != nil {
		r.Fatalf("行を作れない: %v", err)
	}
	return e
}

func TestSurveyHoldsOnAnyEntries(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		sim := newLoopSim(rapid.IntRange(1, 2).Draw(r, "rounds"))
		for i := rapid.IntRange(0, 60).Draw(r, "lines"); i > 0; i-- {
			sim.at += 1000
			e := simAnyEntry(r, sim.at)
			sim.readings[e.Lane()+"#1"] = sim.reading(r, e.Run().Step())
			sim.entries = append(sim.entries, e)
		}
		p := sim.fold()
		simCheckSurvey(r, &loopSim{misses: map[string]int{}, escalated: map[string]bool{}}, p)
		for _, st := range step.Next(p, sim.lanes) {
			if st.Run().Attempt() > step.Table()[simStepIndex(st.Run().Step())].Tries() {
				r.Fatalf("%s: 試行の上限の後に起こした", st.Lane())
			}
		}
	})
}
