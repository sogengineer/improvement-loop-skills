package engine

import (
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestAnAnswerAboutACounterexampleDoesNotApproveASchemaChange(t *testing.T) {
	for id, approves := range map[string]bool{"formal-check-left": false, "schema": true} {
		asked, err := domain.NewJudgedEntry(domain.NewStamp(1, 1, "r1/t", 1), domain.NewRun(domain.StepDesign, domain.NewTarget("t", ""), 1),
			domain.GateAsk, false, `{"questions":[{"id":"`+id+`","premise":"取る前に切れる"}]}`)
		if err != nil {
			t.Fatal(err)
		}
		answered := domain.NewAnsweredEntry(domain.NewStamp(2, 1, "r1/t", 0), `{"question":"`+id+`","choice":"proceed"}`)
		got := progress.FoldWith([]domain.Entry{asked, answered}, Readings).Lane("r1/t").AnswerFor(domain.StepDesign)
		if got != approves {
			t.Fatalf("%s への答えが DB の変更の承認になる: %v", id, got)
		}
	}
}
