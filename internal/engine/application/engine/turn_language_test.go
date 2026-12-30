//declscope:core

package engine

import (
	"regexp"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

var turnJapanese = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}、。「」（）・]`)

func TestYourTurnAndFiguresAreWrittenInTheLoopLanguage(t *testing.T) {
	whole := domain.NewStamp(2, 0, "", 0)
	ended := domain.NewEscalatedEntry(whole, domain.RunTimeLimit, "", 0).WithNote(FollowEndNote)
	if got := TurnText(ended, message.English); turnJapanese.MatchString(got) {
		t.Errorf("追うのをやめた文が英語にならない: %s", got)
	}
	if got, want := TurnText(ended, message.Japanese), "エスカレーション run_time_limit: "+FollowEndNote; got != want {
		t.Errorf("日本語の文が変わった: %s", got)
	}
	stall := []domain.Entry{domain.NewEscalatedEntry(whole, domain.RestartBurst, "", 0)}
	halt := []domain.Entry{domain.NewInstructionEntry(whole, domain.Halt)}
	for _, entries := range [][]domain.Entry{nil, stall, halt} {
		turns := YourTurnsIn(entries, false, message.English)
		if len(turns) != 1 || turnJapanese.MatchString(turns[0].Text) {
			t.Errorf("ループ全体の文が英語にならない: %+v", turns)
		}
	}
	for _, budget := range [][]string{nil, {"rows: 2, over the limit: 0", "a 1/2"}} {
		entries := []domain.Entry{domain.NewLoopStartedEntry(0, "go-2", "d", 1)}
		if got := FiguresTableIn(entries, 1, budget, message.English); turnJapanese.MatchString(got) {
			t.Errorf("数字の表に日本語が残る:\n%s", got)
		}
	}
}
