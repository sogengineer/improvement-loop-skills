//declscope:core

// WHY: 上限が足りないことを、コードを書いた後でなく設計を通す前に人に問う
package wrap

import (
	"context"
	"slices"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	// WHY: 依頼文と記録の読みと問いの組み立てが同じ問いを指すので、字を1か所に置く
	RoomQuestion = "budget-room-short"

	roomRaised  = "raised"
	RoomShrink  = "shrink"
	roomProceed = "proceed"
)

// WHY: 関数の値にすると、組み立ての関数が外のコマンドを起こすと lint に読まれるので口にする
type RoomPort interface {
	Measure(ctx context.Context, cwd string) ([]result.Limit, error)
}

// WHY: 数は、残りを超えた上限1つぶん。Other は同じ周のほかのテーマの分で、直しの分も含む
type RoomShort struct {
	Label                                 string
	Value, Limit, Mine, Fix, Other, Short int
}

func (w *work) measureRoom(ctx context.Context) *result.Room {
	if w.d.Room == nil || w.o.Step != domain.StepDesign {
		return nil
	}
	limits, err := w.d.Room.Measure(ctx, w.o.Cwd)
	if err != nil {
		return &result.Room{Skipped: message.FromError(err).In(w.d.Language)}
	}
	return &result.Room{Limits: limits}
}

// WHY: 数えられない回の見込みは比べる相手が無いので、差し戻さずに捨てて進む
func (w *work) judgeRoom(res *result.Step) (out []string) {
	if w.room == nil || res == nil || res.Design == nil {
		return nil
	}
	d := res.Design
	d.Room = w.room
	if w.room.Skipped != "" {
		d.Growth = nil
		return nil
	}
	say := func(t message.Text) { out = append(out, t.In(w.d.Language)) }
	if d.Growth == nil {
		say(message.New("design.growth が無い。増える量を上限の id ごとに書く（何も増えなければ空の並び）",
			"design.growth is missing. Write the growth for each limit id (an empty list if nothing grows)"))
	}
	for i, g := range d.Growth {
		if !slices.ContainsFunc(w.room.Limits, func(l result.Limit) bool { return l.ID == g.ID }) {
			say(message.New("design.growth[%d].id の %s は上限の id に無い", "design.growth[%d].id is %s, which is not a limit id", i, g.ID))
		}
		if g.Amount < 0 {
			say(message.New("design.growth[%d].amount は0以上にする", "design.growth[%d].amount must be 0 or more", i))
		}
	}
	return out
}

// WHY: 問いは上限が幾つ足りなくても1つ。人が何度も答えずに済む
func AskRoom(l message.Language, shorts []RoomShort) result.Question {
	say := func(t message.Text) string { return t.In(l) }
	lines := make([]string, 0, len(shorts))
	for _, s := range shorts {
		lines = append(lines, say(message.New("「%s」は今 %d・上限 %d。このテーマの見込み %d、直しの分 %d、ほかのテーマの分 %d で、%d 足りません。",
			"\"%s\": now %d, limit %d. This theme's estimate %d, review fixes %d, other themes %d; short by %d.",
			s.Label, s.Value, s.Limit, s.Mine, s.Fix, s.Other, s.Short)))
	}
	return result.Question{
		ID: RoomQuestion, Kind: "decision",
		Title:   say(message.New("上限の残りが足りません。どうしますか", "There is not enough room under the limits. What now?")),
		Premise: strings.Join(lines, "\n"),
		Choices: []result.Choice{
			{ID: roomRaised, Label: say(message.New("上限を上げて main に入れた", "Raised the limit and merged to main")),
				Effect: say(message.New("前の設計を保って出し直し、実装へ進みます", "The same design is sent again and implementation starts"))},
			{ID: RoomShrink, Label: say(message.New("今の上限に収まる設計にやり直す", "Redo the design to fit the limits")),
				Effect: say(message.New("作る範囲や作りを小さくして、設計からやり直します", "Redoes the design with a smaller scope or structure"))},
			{ID: roomProceed, Label: say(message.New("今の上限のまま進める", "Go on with the current limits")),
				Effect: say(message.New("設計を保って実装へ進みます。実際に超えたら、また問います", "Keeps the design and implements. If a limit is really exceeded, you are asked again"))},
		},
		Recommended: roomRaised,
		Why:         say(message.New("このままでは、見込みとレビューの直しの分が残りに入りません", "The estimate and review fixes do not fit in the room left")),
	}
}
