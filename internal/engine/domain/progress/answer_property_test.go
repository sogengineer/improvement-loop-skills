//declscope:namespace fold

package progress_test

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestTheFoldBindsOnlyAnAnswerWithTextToTheAskedStep(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		asked := rapid.SampledFrom([]domain.StepID{domain.StepDesign, domain.StepReview, domain.StepAccept}).Draw(rt, "asked")
		text := rapid.SampledFrom([]string{"", `{"choice":"c"}`}).Draw(rt, "text")
		p := progress.FoldWith([]domain.Entry{
			domain.NewLoopStartedEntry(1, "test", "digest", 1),
			foldJudged("r1/t", foldThemeStep(asked), domain.GateAsk),
			domain.NewAnsweredEntry(domain.NewStamp(2, 1, "r1/t", 0), text),
		}, nil)
		l := p.Lane("r1/t")
		if l.Asking() || l.AnswerFor(asked) != (text != "") {
			rt.Fatalf("答えの字 %q: 問い中 %v・答えが結ばれた %v", text, l.Asking(), l.AnswerFor(asked))
		}
	})
}
