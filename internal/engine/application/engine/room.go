//declscope:core

package engine

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: レビューの直しは、作った分と同じくらい増える。見込みだけで比べると、直しの途中で上限に当たる
const roomFactor = 2

// WHY: 通る設計にだけ足す。ほかの問いや通らない理由がある回に足すと、人に届く問いが2つになる
func roomQuestion(l message.Language, p progress.Progress, entries []domain.Entry, round int, theme string, d *result.Design) (result.Question, bool) {
	var none result.Question
	if d.Room == nil || d.Room.Skipped != "" {
		return none, false
	}
	lane := progress.ThemeLane(round, theme)
	if _, answered := roomAnswer(entries, lane); answered {
		return none, false
	}
	mine, others := growthOf(d), otherGrowth(p, entries, round, theme)
	var shorts []wrap.RoomShort
	for _, l := range d.Room.Limits {
		// WHY: このテーマが増やさない上限は、小さくする物が無いので問わない
		if mine[l.ID] == 0 {
			continue
		}
		estimate, other := mine[l.ID], roomFactor*others[l.ID]
		fix := (roomFactor - 1) * estimate
		if short := estimate + fix + other - (l.Limit - l.Value); short > 0 {
			shorts = append(shorts, wrap.RoomShort{Label: l.Label, Value: l.Value, Limit: l.Limit, Mine: estimate, Fix: fix, Other: other, Short: short})
		}
	}
	if len(shorts) == 0 {
		return none, false
	}
	return wrap.AskRoom(l, shorts), true
}

func growthOf(d *result.Design) map[string]int {
	out := map[string]int{}
	for _, g := range d.Growth {
		out[g.ID] = g.Amount
	}
	return out
}

// WHY: 打ち切ったテーマは何も作らないので数えない。公開を通って閉じた物は、PR が main に入る
func otherGrowth(p progress.Progress, entries []domain.Entry, round int, theme string) map[string]int {
	out := map[string]int{}
	for _, name := range p.Round(round).Themes() {
		t, ok := p.Theme(round, name)
		if !ok || name == theme || t.Closed() && !t.Passed(domain.StepPublish) {
			continue
		}
		if d := passedDesign(entries, t.Lane()); d != nil {
			for id, amount := range growthOf(d) {
				out[id] += amount
			}
		}
	}
	return out
}

// WHY: 問うて止まっている設計や断られた設計の見込みは、まだ作ると決まっていない
func passedDesign(entries []domain.Entry, lane string) *result.Design {
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if e.Lane() != lane || e.Kind() != domain.RunEnded || e.Decision() != domain.GatePass || e.Run().Step() != domain.StepDesign {
			continue
		}
		if r, ok := result.Decode(e.StepResult()); ok {
			return r.Design
		}
	}
	return nil
}

// WHY: 答えは設計をやり直しても実装から戻っても残る。ステップの通過で消える「人の答え」とは別に引く
func roomAnswer(entries []domain.Entry, lane string) (Heard, bool) {
	asked := -1
	var out Heard
	found := false
	for i, e := range entries {
		var a result.Answer
		switch {
		case e.Lane() != lane:
		case e.Kind() == domain.RunEnded && e.Decision() == domain.GateAsk:
			asked = i
		case e.Kind() == domain.Answered && asked >= 0 && json.Unmarshal([]byte(e.Answer()), &a) == nil && a.Question == wrap.RoomQuestion:
			out, found = Heard{Answer: a, Ask: entries[asked]}, true
		}
	}
	return out, found
}

func roomSection(room *result.Room, entries []domain.Entry, lane string) string {
	if room == nil || room.Skipped != "" {
		return ""
	}
	lines := make([]string, 0, len(room.Limits)+2)
	for _, l := range room.Limits {
		lines = append(lines, fmt.Sprintf("- %s（%s）: 今の値 %d / 上限 %d / 残り %d", l.ID, l.Label, l.Value, l.Limit, l.Limit-l.Value))
	}
	heard, ok := roomAnswer(entries, lane)
	if !ok {
		return strings.Join(lines, "\n")
	}
	title, choice := heard.Chosen()
	answer := "\nこの上限の問いの人の答え: " + title + " → " + choice.Label
	if heard.Text != "" {
		answer += "。補足: " + heard.Text
	}
	next := "前の設計を保って出し直す。上の値が古いことがあるので、古い上限に合わせて作る範囲を削らない。"
	if heard.Choice == wrap.RoomShrink {
		next = "見込みの2倍が残りに収まる設計にやり直す。"
	}
	return strings.Join(append(lines, answer, next), "\n")
}
