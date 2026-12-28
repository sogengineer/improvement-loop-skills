//declscope:namespace hunt

package step_test

import (
	"strconv"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type huntLoop struct {
	t        *testing.T
	entries  []domain.Entry
	readings map[string]progress.Reading
	token    int64
	at       domain.Instant
	main     string
	pulled   map[string]string
}

func newHuntLoop(t *testing.T) *huntLoop {
	return &huntLoop{t: t, readings: map[string]progress.Reading{}, entries: []domain.Entry{domain.NewLoopStartedEntry(1, "test", "digest", 1)}}
}

func (h *huntLoop) lanes(string) (bool, bool) { return true, false }

func (h *huntLoop) fold() progress.Progress {
	return progress.FoldWith(h.entries, func(e domain.Entry) progress.Reading {
		return h.readings[e.Lane()+"#"+strconv.FormatInt(e.Token(), 10)]
	}).WithMain(h.main).WithPulled(h.pulled)
}

func (h *huntLoop) find(lane string, id domain.StepID) (step.Start, bool) {
	for _, s := range step.Next(h.fold(), h.lanes) {
		if s.Lane() == lane && s.Run().Step() == id {
			return s, true
		}
	}
	return step.Start{}, false
}

// WHY: 進みの畳みは実行の終わりで同じ番号の検査の組の行を引くので、その行を先に書く
func (h *huntLoop) run(lane string, id domain.StepID, facts step.Facts, rd progress.Reading, tree string) step.Verdict {
	h.t.Helper()
	st, ok := h.find(lane, id)
	if !ok {
		h.t.Fatalf("Next に %s:%s が無い", lane, id)
	}
	v := step.Judge(st.Run(), h.fold(), facts)
	h.token++
	h.at += 1000
	stamp := domain.NewStamp(h.at, st.Round(), lane, h.token)
	h.readings[lane+"#"+strconv.FormatInt(h.token, 10)] = rd
	if tree != "" {
		h.entries = append(h.entries, domain.NewCheckRanEntry(stamp, "go", tree, v.Decision() == domain.GatePass, 1, ""))
	}
	e, err := domain.NewJudgedEntry(stamp, st.Run(), v.Decision(), v.Closes(), "{}")
	if err != nil {
		h.t.Fatal(err)
	}
	h.entries = append(h.entries, e)
	return v
}

func (h *huntLoop) design(slices ...progress.Slice) step.Verdict {
	return h.run("r1/t", domain.StepDesign, step.NewDesignFacts(nil, 0, slices, false), progress.NewDesignReading(slices, nil), "")
}

func (h *huntLoop) start(slices ...progress.Slice) {
	h.run("r1", domain.StepIntake, step.NewIntakeFacts([]step.Request{step.NewRequest("adopt", "t", "")}, 0),
		progress.NewIntakeReading([]progress.Adopted{progress.NewAdopted("t", "ai")}), "")
	if v := h.design(slices...); v.Decision() != domain.GatePass {
		h.t.Fatalf("設計が通らない: %s", v.Why())
	}
}

func (h *huntLoop) slice(id string, d domain.GateDecision) {
	facts := step.NewImplementFacts(1, []string{"f" + id}, true, 0, d == domain.GateBack)
	if v := h.run("r1/t/"+id, domain.StepImplement, facts, progress.Reading{}, ""); v.Decision() != d {
		h.t.Fatalf("スライス %s が %s でない: %s", id, d, v.Why())
	}
}

func (h *huntLoop) pass(id domain.StepID, facts step.Facts, tree string) {
	h.t.Helper()
	if v := h.run("r1/t", id, facts, progress.Reading{}, tree); v.Decision() != domain.GatePass {
		h.t.Fatalf("%s が通らない: %s", id, v.Why())
	}
}

func huntSlice(id string) progress.Slice { return progress.NewSlice(id, nil, []string{"f" + id}) }

func TestRedesignBuildsAndReviewsAgain(t *testing.T) {
	h := newHuntLoop(t)
	h.start(huntSlice("a"), huntSlice("b"))
	h.slice("a", domain.GatePass)
	h.slice("b", domain.GateBack)
	if v := h.design(huntSlice("a")); v.Decision() != domain.GateRedo {
		t.Fatalf("取り込んだスライスの id を使い直した設計が通った: %s", v.Decision())
	}
	h.design(huntSlice("c"))
	if _, ok := h.find("r1/t/c", domain.StepImplement); !ok {
		t.Fatal("新しい設計のスライスが起こせない")
	}
	h.slice("c", domain.GatePass)
	h.pass(domain.StepCheck, step.NewCheckFacts(true, "w1"), "w1")
	for _, id := range []domain.StepID{domain.StepAccept, domain.StepPublish} {
		if _, ok := h.find("r1/t", id); ok {
			t.Fatalf("レビューの前に %s を起こせる", id)
		}
	}
	b := newHuntLoop(t)
	b.start(huntSlice("c"))
	b.slice("c", domain.GatePass)
	b.pass(domain.StepCheck, step.NewCheckFacts(true, "w1"), "w1")
	b.pass(domain.StepReview, step.NewReviewFacts(0, 0), "")
	b.pass(domain.StepAccept, step.NewAcceptFacts([]string{"c1"}, 0), "")
	b.run("r1/t", domain.StepPublish, step.NewPublishFacts("draft", true, "w1", "", true), progress.Reading{}, "")
	if v := b.run("r1/t", domain.StepImplement, step.NewImplementFacts(0, nil, false, 0, true), progress.Reading{}, ""); v.Decision() != domain.GateBack {
		t.Fatalf("直しの要件の誤りの申告が戻すにならない: %s", v.Decision())
	}
	if v := b.design(huntSlice("c")); v.Decision() != domain.GateRedo {
		t.Fatalf("同じ id の設計が通った: %s", v.Decision())
	}
	b.design(huntSlice("d"))
	b.slice("d", domain.GatePass)
	b.pass(domain.StepCheck, step.NewCheckFacts(true, "w2"), "w2")
	for _, id := range []domain.StepID{domain.StepAccept, domain.StepPublish} {
		if _, ok := b.find("r1/t", id); ok {
			t.Fatalf("設計のやり直しの後、レビューの前に %s を起こせる", id)
		}
	}
}

func TestPublishNeedsAKnownCheckedTree(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		trees := []string{"", "w1", "w2"}
		checked, now := rapid.SampledFrom(trees).Draw(r, "checked"), rapid.SampledFrom(trees).Draw(r, "now")
		check := domain.NewRun(domain.StepCheck, domain.NewTarget("t", ""), 1)
		if v := step.Judge(check, progress.Progress{}, step.NewCheckFacts(true, checked)); (v.Decision() == domain.GatePass) != (checked != "") {
			r.Fatalf("検査の木 %q で %s", checked, v.Decision())
		}
		ended, err := domain.NewJudgedEntry(domain.NewStamp(1, 1, "r1/t", 1), check, domain.GatePass, false, "{}")
		if err != nil {
			r.Fatal(err)
		}
		p := progress.FoldWith([]domain.Entry{domain.NewLoopStartedEntry(1, "t", "d", 1),
			domain.NewCheckRanEntry(domain.NewStamp(1, 1, "r1/t", 1), "go", checked, true, 1, ""), ended}, nil)
		v := step.Judge(domain.NewRun(domain.StepPublish, domain.NewTarget("t", ""), 1), p, step.NewPublishFacts("draft", true, now, "", false))
		if want := now != "" && now == checked; (v.Decision() == domain.GatePass) != want {
			r.Fatalf("検査の木 %q・PR の木 %q で %s", checked, now, v.Decision())
		}
	})
}

func TestMergeLaneFollowsMain(t *testing.T) {
	h := newHuntLoop(t)
	h.start(huntSlice("a"))
	h.slice("a", domain.GatePass)
	h.pass(domain.StepCheck, step.NewCheckFacts(true, "w1"), "w1")
	h.pass(domain.StepReview, step.NewReviewFacts(0, 0), "")
	h.pass(domain.StepAccept, step.NewAcceptFacts([]string{"c1"}, 0), "")
	h.run("r1/t", domain.StepPublish, step.NewPublishFacts("draft", true, "w1", "", false), progress.NewPublishReading("w1", "m1", "draft"), "")
	h.main = "m1"
	if _, ok := h.find("r1/t/main-1", domain.StepPublish); ok {
		t.Fatal("main が動いていないのに取り込みを起こす")
	}
	if _, ok := h.find("r1", domain.StepRetro); !ok {
		t.Fatal("テーマが閉じたのに周を閉じられない")
	}
	h.main = "m2"
	lane := "r1/t/main-1"
	if v := h.run(lane, domain.StepPublish, step.NewPublishFacts("draft", true, "w1", "", true), progress.NewPublishReading("w1", "m1", "draft"), ""); v.Decision() != domain.GateBack {
		t.Fatalf("衝突が戻すにならない: %s", v.Decision())
	}
	h.run(lane, domain.StepImplement, step.NewImplementFacts(1, []string{"x"}, true, 0, false), progress.Reading{}, "")
	h.run(lane, domain.StepCheck, step.NewCheckFacts(true, "w2"), progress.Reading{}, "w2")
	if v := h.run(lane, domain.StepPublish, step.NewPublishFacts("draft", true, "w3", "", false), progress.NewPublishReading("w3", "m2", "draft"), ""); v.Decision() != domain.GateRedo {
		t.Fatalf("main の取り込みで木が変わったのに検査へ戻らない: %s", v.Decision())
	}
	h.run(lane, domain.StepCheck, step.NewCheckFacts(true, "w3"), progress.Reading{}, "w3")
	if v := h.run(lane, domain.StepPublish, step.NewPublishFacts("draft", true, "w3", "", false), progress.NewPublishReading("w3", "m2", "draft"), ""); !v.Closes() {
		t.Fatalf("取り込みの PR の公開が閉じない: %s %s", v.Decision(), v.Why())
	}
	if _, ok := h.find(lane, domain.StepPublish); ok {
		t.Fatal("閉じた取り込みのレーンをまた起こす")
	}
	h.main = "m3"
	h.run("r1/t/main-2", domain.StepPublish, step.NewPublishFacts("merged", true, "w3", "", false), progress.NewPublishReading("w3", "m3", "merged"), "")
	h.main = "m4"
	for _, s := range step.Next(h.fold(), h.lanes) {
		if domain.ThemeMainLane(s.Lane()) {
			t.Fatalf("マージ済みの PR へ取り込みを起こす: %s", s.Lane())
		}
	}
}

func TestMergeLaneFixGetsOneTry(t *testing.T) {
	h := newHuntLoop(t)
	h.start(huntSlice("a"))
	h.slice("a", domain.GatePass)
	h.pass(domain.StepCheck, step.NewCheckFacts(true, "w1"), "w1")
	h.pass(domain.StepReview, step.NewReviewFacts(0, 0), "")
	h.pass(domain.StepAccept, step.NewAcceptFacts([]string{"c1"}, 0), "")
	h.run("r1/t", domain.StepPublish, step.NewPublishFacts("draft", true, "w1", "", false), progress.NewPublishReading("w1", "m1", "draft"), "")
	h.main = "m2"
	h.run("r1/t/main-1", domain.StepPublish, step.NewPublishFacts("draft", true, "w1", "", true), progress.Reading{}, "")
	h.run("r1/t/main-1", domain.StepImplement, step.NewImplementFacts(0, nil, false, 1, false), progress.Reading{}, "")
	for _, s := range step.Survey(h.fold(), h.lanes) {
		if s.Lane() == "r1/t/main-1" && s.State() != step.StateStopped {
			t.Fatalf("直しが1回通らなかった取り込みのレーンが %s", s.State())
		}
	}
}

func TestRetryCountsMatchTheLaneFold(t *testing.T) {
	limits := domain.DefaultLimits()
	for _, row := range step.Table() {
		limits = limits.WithStep(row.ID(), row.Tries(), domain.Hour)
	}
	steps := []domain.StepID{domain.StepImplement, domain.StepCheck, domain.StepReview, domain.StepAccept, domain.StepPublish}
	rapid.Check(t, func(r *rapid.T) {
		lane := "r1/t"
		rec := domain.NewRecord()
		entries := []domain.Entry{domain.NewLoopStartedEntry(1, "t", "d", 1)}
		runs := int64(rapid.IntRange(1, 30).Draw(r, "runs"))
		for tok := int64(1); tok <= runs; tok++ {
			id := rapid.SampledFrom(steps).Draw(r, "step")
			run := domain.NewRun(id, domain.NewTarget("t", ""), 1)
			stamp := domain.NewStamp(domain.Instant(tok*1000), 1, lane, tok)
			end := domain.NewReapedEntry(stamp, run, domain.NoReply, false)
			if d := rapid.SampledFrom(append(domain.GateDecisions(), "")).Draw(r, "decision"); d != "" && d != domain.GateAbandon && d != domain.GateAsk {
				end, _ = domain.NewJudgedEntry(stamp, run, d, false, "{}") // WHY: 知っている通過判定の値だけを引く
			}
			for _, e := range []domain.Entry{domain.NewIssuedEntry(stamp, run, stamp.At().Add(domain.Hour)), end.WithSeat("m", "").WithUsage(domain.NewUsage(1, 0, 0))} {
				next, err := rec.Apply(e)
				if err != nil {
					r.Fatalf("%s を受け付けない: %v", e.Kind(), err)
				}
				rec, entries = next, append(entries, e)
			}
			p := progress.FoldWith(entries, nil)
			for _, s := range steps {
				got, want := rec.Lane(lane).TriesAt(s), p.Lane(lane).Attempts(s)
				if got != want {
					r.Fatalf("%s の数え: レーンの畳み %d・進みの畳み %d", s, got, want)
				}
				stopped := want+1 > limits.StepTries(s)
				if _, hit := limits.Reached(rec.Lane(lane), s); stopped && !hit {
					r.Fatalf("エンジンは %s を止めるのに、ランナーの上限が当たらない（%d 回）", s, want)
				}
			}
		}
	})
}
