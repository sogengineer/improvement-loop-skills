//declscope:core

package engine

import (
	"encoding/json"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestTheBriefCopiesTheHumanAnswerFromTheRecordAndNeverARowWithNoAnswerText(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		lane := rapid.SampledFrom([]string{"r1/t", "r1/t/s1"}).Draw(rt, "lane")
		asked := rapid.SampledFrom([]domain.StepID{domain.StepDesign, domain.StepReview, domain.StepImplement}).Draw(rt, "asked")
		other := rapid.SampledFrom([]domain.StepID{domain.StepDesign, domain.StepReview, domain.StepImplement}).Draw(rt, "other")
		choice := rapid.StringMatching(`[a-z]{1,8}`).Draw(rt, "choice")
		human := rapid.Bool().Draw(rt, "human")
		text := ""
		if human {
			raw, err := json.Marshal(result.Answer{Question: "q1", Choice: choice})
			if err != nil {
				rt.Fatal(err)
			}
			text = string(raw)
		}
		entries := []domain.Entry{wiringEnd(t, lane, asked, domain.GateAsk, 1, "{}"), domain.NewAnsweredEntry(domain.NewStamp(2, 1, lane, 0), text)}
		got := answers(entries, lane, asked)
		switch {
		case human && (len(got) != 1 || got[0].Choice != choice):
			rt.Fatalf("人の答えが依頼文に写らない: %+v", got)
		case !human && len(got) != 0:
			rt.Fatalf("答えの字が空の行を人の答えとして依頼文に入れた: %+v", got)
		}
		if other != asked && len(answers(entries, lane, other)) != 0 {
			rt.Fatalf("問うていないステップの依頼文に答えが入った")
		}
	})
}
