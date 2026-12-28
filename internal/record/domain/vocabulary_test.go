package domain

import "testing"

func TestGateDecisionOutcome(t *testing.T) {
	want := map[GateDecision]Outcome{GatePass: Progressed, GateRedo: Reaped, GateBack: Reaped, GateAsk: Asked, GateAbandon: Progressed}
	if len(GateDecisions()) != len(want) {
		t.Fatalf("通過判定の値は %d つ。今は %d", len(want), len(GateDecisions()))
	}
	for _, d := range GateDecisions() {
		got, ok := d.Outcome()
		if !ok || got != want[d] {
			t.Errorf("%s の終わり方は %s。今は %s", d, want[d], got)
		}
	}
	if _, ok := GateDecision("skip").Outcome(); ok {
		t.Error("知らない通過判定の値に終わり方を返した")
	}
}

func TestJudgedEntryCloses(t *testing.T) {
	stamp, run := NewStamp(1, 1, "r1/a", 1), NewRun(StepPublish, NewTarget("a", ""), 1)
	cases := []struct {
		decision GateDecision
		closes   bool
		want     bool
	}{
		{GatePass, true, true}, {GatePass, false, false}, {GateAbandon, false, true},
		{GateRedo, true, false}, {GateBack, true, false}, {GateAsk, true, false},
	}
	for _, c := range cases {
		e, err := NewJudgedEntry(stamp, run, c.decision, c.closes, "")
		if err != nil {
			t.Fatal(err)
		}
		if e.Closes() != c.want || e.Reason() != ReplyRecorded {
			t.Errorf("%s（closes=%v）: レーンを閉じるかは %v。今は %v（終了理由 %s）", c.decision, c.closes, c.want, e.Closes(), e.Reason())
		}
	}
	if _, err := NewJudgedEntry(stamp, run, "skip", false, ""); err == nil {
		t.Error("知らない通過判定の値の行を作れた")
	}
}

func TestVocabularySizesStayInBudget(t *testing.T) {
	const (
		maxEntryKinds   = 12
		maxReasons      = 8
		maxInstructions = 3
		maxSteps        = 10
	)
	if n := len(EntryKinds()); n > maxEntryKinds {
		t.Errorf("記録の行の種類が %d（上限 %d）", n, maxEntryKinds)
	}
	if n := len(Reasons()); n > maxReasons {
		t.Errorf("終了理由が %d（上限 %d）", n, maxReasons)
	}
	if n := len(Instructions()); n > maxInstructions {
		t.Errorf("指示が %d（上限 %d）", n, maxInstructions)
	}
	if n := len(StepIDs()); n > maxSteps {
		t.Errorf("ステップが %d（上限 %d）", n, maxSteps)
	}
}
