//declscope:core

package boardview

import (
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/wording"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: 理由と時刻を別々に決めると、出した理由と違う行の時刻が並ぶ
func (t theme) abandoned(l message.Language) (string, domain.Instant) {
	for _, e := range t.entries {
		if e.Kind() == domain.InstructionKind && e.Instruction() == domain.Abandon && !domain.ThemeMainLane(e.Lane()) {
			return wording.AbandonedByYou.In(l), e.At()
		}
	}
	for _, e := range t.entries {
		if e.Kind() == domain.RunEnded && e.Run().Step() == domain.StepDesign && e.Decision() == domain.GateAbandon {
			return wording.AbandonedPremise.In(l) + premiseMissed(e, l), e.At()
		}
	}
	if t.prState() == prClosed {
		return wording.AbandonedClosed.In(l), t.publishedAs
	}
	var last domain.Instant
	if n := len(t.entries); n > 0 {
		last = t.entries[n-1].At()
	}
	return wording.AbandonedOther.In(l), last
}

// WHY: miss は分類の英語の値なので出さず、外れた前提の文を出す
func premiseMissed(e domain.Entry, l message.Language) string {
	r, ok := result.Decode(e.StepResult())
	if !ok || r.Design == nil {
		return ""
	}
	var claims []string
	for _, p := range r.Design.Premises {
		if p.Miss != "" {
			claims = append(claims, wording.Clean(p.Claim, l))
		}
	}
	if len(claims) == 0 {
		return ""
	}
	return ": " + strings.Join(claims, message.New("・", " · ").In(l))
}
