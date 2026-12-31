//declscope:core

package engine

import (
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	rulesBefore = "決まりのコマンドは、今回の作業の前の中身で落ちていた（落ちた所の抜粋）:"
	rulesLeft   = "前の返答の後に残った決まりの違反がある。直してコミットする。"
)

func rulesNotes(in wrap.BriefInputs) string {
	out := ""
	if in.RulesBefore != "" {
		out += "\n" + rulesBefore + "\n" + in.RulesBefore
	}
	e := lastRecorded(in.Entries, in.Order.Lane, domain.StepImplement)
	// WHY: 通ったか設計へ戻った回の違反は、次の仕事の物ではない
	if e == nil || e.Decision() == domain.GatePass || e.Decision() == domain.GateBack {
		return out
	}
	r, ok := result.Decode(e.StepResult())
	if !ok || r.Implement == nil || r.Implement.Rules == nil || r.Implement.Rules.Violation == "" {
		return out
	}
	out += "\n" + rulesLeft
	// WHY: やり直しの理由に同じ抜粋が載る回は、2度載せない
	ends := laneEnds(in.Entries, in.Order.Lane)
	if len(ends) == 0 || !strings.Contains(ends[len(ends)-1].Note(), r.Implement.Rules.Violation) {
		out += "\n" + r.Implement.Rules.Violation
	}
	return out + wholeOutput(in, domain.StepImplement)
}
