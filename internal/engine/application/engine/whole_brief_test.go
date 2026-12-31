package engine

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestTheNextBriefCarriesTheRulesViolationOnce(t *testing.T) {
	const excerpt, lane = "a.go:3: 行が長い", "r1/t/a"
	entry := func(d domain.GateDecision, note string) domain.Entry {
		raw, err := encodeResult(&result.Step{Implement: &result.Implement{Rules: &result.Rules{Violation: excerpt}}})
		if err != nil {
			t.Fatal(err)
		}
		e, err := domain.NewJudgedEntry(domain.NewStamp(1, 1, lane, 3), domain.NewRun(domain.StepImplement, domain.NewTarget("t", "a"), 1), d, false, raw)
		if err != nil {
			t.Fatal(err)
		}
		return e.WithNote(note)
	}
	notes := func(before string, entries ...domain.Entry) string {
		return rulesNotes(wrap.BriefInputs{Order: shape.Order{Round: 1, Lane: lane, Theme: "t", Slice: "a", ResultPath: "/loop/steps/now.result.json"},
			RulesBefore: before, Entries: entries})
	}
	if got := notes(""); got != "" {
		t.Errorf("前の回が無いのに足した %q", got)
	}
	if got := notes("前から落ちる所"); !strings.Contains(got, rulesBefore+"\n前から落ちる所") {
		t.Errorf("作業の前の落ち %q", got)
	}
	got := notes("", entry(domain.GateAsk, ""))
	if !strings.Contains(got, rulesLeft) || !strings.Contains(got, excerpt) || !strings.Contains(got, wrap.StepFile("/loop/steps", lane, 3, ".check.log")) {
		t.Errorf("問いの後は抜粋と出力の場所を渡す %q", got)
	}
	got = notes("", entry(domain.GateRedo, "決まりが落ちた\n"+excerpt))
	if !strings.Contains(got, rulesLeft) || strings.Contains(got, excerpt) {
		t.Errorf("やり直しの理由にある抜粋は重ねない %q", got)
	}
	for _, d := range []domain.GateDecision{domain.GatePass, domain.GateBack} {
		if got := notes("", entry(d, "")); got != "" {
			t.Errorf("%s の後に前の違反を渡した %q", d, got)
		}
	}
}
