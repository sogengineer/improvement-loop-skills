//go:build unix

//declscope:namespace real

package scenario

import (
	"slices"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/scenario/script"
)

func TestScenarioRealFixAfterAcceptIsReviewedBeforeThePull(t *testing.T) {
	t.Parallel()
	w := realWorld(t)
	w.rule(string(domain.StepAccept), script.DoUnmet, 1)
	w.startRunner(false)
	w.until("受け入れの後の直しが PR になり、周が閉じる", realLimit, flowFinished(w))
	want := []domain.StepID{domain.StepDesign, domain.StepCheck, domain.StepReview, domain.StepAccept,
		domain.StepImplement, domain.StepCheck, domain.StepReview, domain.StepAccept, domain.StepPublish}
	var got []domain.StepID
	for _, e := range w.entries() {
		if e.Kind() == domain.RunEnded && e.Lane() == flowThemeLane {
			got = append(got, e.Run().Step())
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("テーマのレーンの並び %v（欲しいのは %v）\n%s", got, want, w.tail())
	}
	w.onePullRequest()
}
