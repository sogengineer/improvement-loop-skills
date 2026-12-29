//declscope:namespace hunt

package domain_test

import (
	"errors"
	"regexp"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

var huntJapanese = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}、。「」（）・]`)

func TestThemeLimitNoteIsWrittenInTheLanguageOfTheLoop(t *testing.T) {
	for l, japanese := range map[message.Language]bool{message.Japanese: true, message.English: false, "": true} {
		limits := domain.DefaultLimits().WithThemeTries(1).WithLanguage(l)
		h := newHuntRec()
		h.run("r1/t/a", domain.StepImplement, domain.GatePass, false, 1)
		e, hit := limits.LimitEscalation(h.stamp("r1/t", 0), h.rec, "r1/t", domain.StepCheck)
		if !hit || (e.Note() == domain.ThemeLimitNote) != japanese || huntJapanese.MatchString(e.Note()) != japanese {
			t.Errorf("言語 %q のテーマ全体の上限の note: %v %q", l, hit, e.Note())
		}
	}
}

func TestARefusedLineSpeaksBothLanguages(t *testing.T) {
	_, err := domain.NewRecord().Apply(domain.NewWokeEntry(domain.NewStamp(1, 1, "a", 0)))
	var refused *domain.RefusedError
	if !errors.As(err, &refused) {
		t.Fatalf("受け付けない行の誤りに届かない: %v", err)
	}
	huntSpoken(t, message.FromError(err), `記録の行（woke・レーン "a"）を受け付けない: 今の状態からは移れない`,
		`The record line (woke, lane "a") was refused: the lane cannot move from its current state`)
}

func huntSpoken(t *testing.T, text message.Text, ja, en string) {
	t.Helper()
	if text.In(message.Japanese) != ja || text.In(message.English) != en {
		t.Errorf("%q・%q（期待 %q・%q）", text.In(message.Japanese), text.In(message.English), ja, en)
	}
}
