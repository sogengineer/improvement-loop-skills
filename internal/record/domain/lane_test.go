package domain

import (
	"testing"

	"pgregory.net/rapid"
)

type laneRec struct {
	rec Record
	at  Instant
}

var laneSteps = []StepID{StepCheck, StepReview, StepAccept, StepPublish, StepImplement}

func (h *laneRec) apply(e Entry) bool {
	next, err := h.rec.Apply(e)
	if err == nil {
		h.rec = next
	}
	return err == nil
}

func (h *laneRec) stamp(lane string, token int64) Stamp {
	h.at += 1000
	return NewStamp(h.at, 1, lane, token)
}

func (h *laneRec) run(lane string, id StepID, d GateDecision) {
	tok := h.rec.Lane(lane).Token() + 1
	run := NewRun(id, NewTarget("t", ""), 1)
	if !h.apply(NewIssuedEntry(h.stamp(lane, tok), run, h.at.Add(Hour))) {
		return
	}
	end, err := NewJudgedEntry(h.stamp(lane, tok), run, d, false, "{}")
	if err != nil {
		panic(err)
	}
	h.apply(end.WithSeat("m", "").WithUsage(NewUsage(1, 0, 0)))
}

func TestAnAnsweredRowWakesTheLaneAndBindsToTheAskedStepWhateverItsText(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		h := &laneRec{rec: NewRecord(), at: Instant(1797552000000)}
		lane := rapid.SampledFrom([]string{"r1/t", "r1/t/s1"}).Draw(rt, "lane")
		asked := rapid.SampledFrom(laneSteps).Draw(rt, "asked")
		text := rapid.SampledFrom([]string{"", `{"choice":"c"}`}).Draw(rt, "text")
		h.run(lane, asked, GateAsk)
		if !h.apply(NewAnsweredEntry(h.stamp(lane, 0), text)) {
			rt.Fatalf("答え待ちのレーンが答えの行を受けない")
		}
		l := h.rec.Lane(lane)
		if l.State() != Pending || !l.answers[asked] || !l.Answer() {
			rt.Fatalf("答えの字 %q: 状態 %s・答えが結ばれた %v", text, l.State(), l.answers[asked])
		}
	})
}

func TestAnswerStaysWithTheAskedStep(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		h := &laneRec{rec: NewRecord(), at: Instant(1797552000000)}
		lane := "r1/t"
		asked := rapid.SampledFrom(laneSteps).Draw(r, "asked")
		h.run(lane, asked, GateAsk)
		h.apply(NewAnsweredEntry(h.stamp(lane, 0), "{}"))
		for i := rapid.IntRange(0, 12).Draw(r, "runs"); i > 0; i-- {
			id := rapid.SampledFrom(laneSteps).Draw(r, "step")
			d := rapid.SampledFrom([]GateDecision{GatePass, GateRedo, GateBack}).Draw(r, "decision")
			had := h.rec.Lane(lane).answers[asked]
			h.run(lane, id, d)
			l := h.rec.Lane(lane)
			passed := id == asked && d == GatePass
			switch {
			case had && passed && l.answers[asked]:
				r.Fatalf("%s が通ったのに答えが残った", asked)
			case had && !passed && !l.answers[asked]:
				r.Fatalf("%s の答えが、%s の %s で外れた", asked, id, d)
			}
			for _, other := range laneSteps {
				if other != asked && l.answers[other] {
					r.Fatalf("問うていない %s に答えが付いた", other)
				}
			}
		}
	})
}

func TestDenialCountResetsOnProgressAndRetry(t *testing.T) {
	at := Instant(1797552000000)
	theme := NewRun(StepDesign, NewTarget("t", ""), 1)
	stamp := func(at Instant, token int64) Stamp { return NewStamp(at, 1, "a", token) }
	const text = "Bash(rm -rf build)"
	denied := func(token int64) []Entry {
		return []Entry{
			NewIssuedEntry(stamp(at, token), theme, at.Add(Hour)),
			NewReapedEntry(stamp(at.Add(Minute), token), theme, PermissionDenied, false).WithNote(text).WithUsage(NewMissingUsage("返答なく終わった")),
		}
	}
	apply := func(rec Record, entries ...Entry) Record {
		t.Helper()
		for _, e := range entries {
			next, err := rec.Apply(e)
			if err != nil {
				t.Fatalf("%s を受け付けない: %v", e.Kind(), err)
			}
			rec = next
		}
		return rec
	}
	rec := apply(NewRecord(), denied(1)...)
	if l := rec.Lane("a"); l.denial != text || l.SameDenial() != 1 {
		t.Fatalf("断りを数えていない: %q %d", l.denial, l.SameDenial())
	}
	passed, err := NewJudgedEntry(stamp(at.Add(Minute), 2), theme, GatePass, false, "{}")
	if err != nil {
		t.Fatal(err)
	}
	progressed := apply(rec, NewIssuedEntry(stamp(at, 2), theme, at.Add(Hour)), passed.WithUsage(NewMissingUsage("エージェントを起こしていない")))
	if l := progressed.Lane("a"); l.denial != "" || l.SameDenial() != 0 {
		t.Fatalf("進んだ後も断りが残る: %q %d", l.denial, l.SameDenial())
	}
	rec = apply(rec, denied(2)...)
	rec = apply(rec, NewEscalatedEntry(stamp(at, 0), RepeatedDenial, PermissionDenied, 0), NewInstructionEntry(stamp(at, 0), Retry))
	if l := rec.Lane("a"); l.denial != "" || l.SameDenial() != 0 {
		t.Fatalf("もう一度の後も断りが残る: %q %d", l.denial, l.SameDenial())
	}
}
