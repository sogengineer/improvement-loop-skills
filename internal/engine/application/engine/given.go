//declscope:core

package engine

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: 依頼文と Board の「受け取ったもの」が同じ拾い方を使う。別々に拾うと、渡していない物を渡したと見せる
type Given struct {
	Back    domain.StepID
	Steers  []Heard
	Answers []Heard
	Decided []Heard
	Handoff *result.Handoff
	Last    domain.Entry
}

type Heard struct {
	result.Answer
	Ask   domain.Entry
	Note  string
	Steer int
}

// WHY: 問いが引けないときは記号のまま返す。引けた案だけが ID を持つので、呼ぶ側は効果を添えるかを ID で分ける
func (h Heard) Chosen() (title string, choice result.Choice) {
	title, choice = h.Question, result.Choice{Label: h.Choice}
	r, ok := result.Decode(h.Ask.StepResult())
	if !ok {
		return title, choice
	}
	for _, q := range r.Questions {
		for _, c := range q.Choices {
			if q.ID == h.Question && c.ID == h.Choice {
				title, choice = q.Title, c
			}
		}
	}
	return title, choice
}

func GivenTo(id domain.StepID, o shape.Order, entries []domain.Entry) Given {
	out := Given{Answers: answers(entries, o.Lane, id),
		Decided: decisions(entries, o, id == domain.StepImplement || id == domain.StepReview || id == domain.StepAccept)}
	if id == domain.StepImplement {
		t, _ := progress.FoldWith(entries, Readings).Theme(o.Round, o.Theme)
		switch {
		// WHY: 取り込みのレーンはスライスの形の対象を持つ。ここで分けないと、戻された理由が渡らない
		case progress.IsMainID(o.Slice) || o.Slice == "" && t.Fix() == domain.StepPublish:
			out.Back = domain.StepPublish
		case o.Slice == "":
			out.Back = t.Fix()
			for _, h := range out.Decided {
				if out.Back == "" && h.Steer > t.Heard() {
					out.Steers = append(out.Steers, h)
				}
			}
		}
	}
	ends := laneEnds(entries, o.Lane)
	for i := len(ends) - 1; i >= 0; i-- {
		if r, ok := result.Decode(ends[i].StepResult()); ok && r.Implement != nil {
			out.Handoff, out.Last = &r.Implement.Handoff, ends[i]
			break
		}
	}
	return out
}

func laneEnds(entries []domain.Entry, lane string) []domain.Entry {
	var out []domain.Entry
	for _, e := range entries {
		if e.Kind() == domain.RunEnded && e.Lane() == lane && !e.NotStarted() {
			out = append(out, e)
		}
	}
	return out
}

// WHY: 始める前の問い（空きの不足）への答えを渡すと、後のエージェントが人の決めた仕様と読む
func startedOnly(entries []domain.Entry) []domain.Entry {
	held := map[string]bool{}
	return slices.DeleteFunc(slices.Clone(entries), func(e domain.Entry) bool {
		if e.Kind() == domain.RunEnded {
			held[e.Lane()] = e.NotStarted()
		}
		return e.NotStarted() || e.Kind() == domain.Answered && held[e.Lane()]
	})
}

// WHY: スライスの答えを後のステップに渡さないと、レビューが同じことをまた問う。設計には同じ答えが「人の答え」で届く
func decisions(entries []domain.Entry, o shape.Order, answered bool) []Heard {
	lane := o.Lane
	if o.Theme != "" {
		lane = progress.ThemeLane(o.Round, o.Theme)
	}
	asked, steers := map[string]domain.Entry{}, 0
	var out []Heard
	for _, e := range startedOnly(entries) {
		var a result.Answer
		switch {
		case e.Lane() != lane && (o.Theme == "" || !strings.HasPrefix(e.Lane(), lane+"/")):
		case e.Kind() == domain.RunEnded && e.Decision() == domain.GateAsk:
			if _, ok := result.Decode(e.StepResult()); ok {
				asked[e.Lane()] = e
			}
		case answered && e.Kind() == domain.Answered && json.Unmarshal([]byte(e.Answer()), &a) == nil:
			out = append(out, Heard{Answer: a, Ask: asked[e.Lane()]})
		case e.Kind() == domain.Steered:
			steers++
			out = append(out, Heard{Note: e.Note(), Steer: steers})
		case e.Instruction() == domain.Retry && strings.TrimSpace(e.Note()) != "":
			out = append(out, Heard{Note: e.Note()})
		}
	}
	return out
}
