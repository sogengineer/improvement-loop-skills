//declscope:core

package engine

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const roomLimitTotal = 18000

// WHY: 残りで書くと、上限の値を変えても場面の意味が変わらない
func roomDesign(left, growth int, schema bool, miss string, asks ...result.Question) func(shape.Order) shape.Outcome {
	return func(o shape.Order) shape.Outcome {
		out := happy(o)
		if o.Step != domain.StepDesign {
			return out
		}
		d := out.Result.Design
		d.Room = &result.Room{Limits: []result.Limit{{ID: "lines", Label: "行数", Value: roomLimitTotal - left, Limit: roomLimitTotal}}}
		d.Growth = []result.Growth{{ID: "lines", Amount: growth}}
		d.SchemaChange = schema
		d.Premises[0].Miss = miss
		out.Result.Questions = asks
		return out
	}
}

func roomIntake(names ...string) func(shape.Order) shape.Outcome {
	return func(o shape.Order) shape.Outcome {
		out := happy(o)
		requests := make([]result.Request, 0, len(names))
		for _, n := range names {
			requests = append(requests, result.Request{ID: n, Title: n, Source: "human", Verdict: "adopt", Theme: n})
		}
		out.Result.Intake.Requests = requests
		return out
	}
}

type roomRun struct {
	t       *testing.T
	e       *Engine
	f       *fakeFiles
	entries []domain.Entry
}

func newRoomRun(t *testing.T, themes ...string) *roomRun {
	t.Helper()
	f := newFakeFiles()
	r := &roomRun{t: t, e: testEngine(f), f: f, entries: []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "d", 1)}}
	r.step("r1", roomIntake(themes...))
	return r
}

func (r *roomRun) ticket(lane string) Ticket {
	r.t.Helper()
	for _, tk := range mustTickets(r.t, r.e, r.entries) {
		if tk.Lane == lane {
			return tk
		}
	}
	r.t.Fatalf("%s の券が無い", lane)
	return Ticket{}
}

// WHY: 問いの有無は最後の行の結果で見る
func (r *roomRun) step(lane string, out func(shape.Order) shape.Outcome) (domain.GateDecision, *result.Step) {
	r.t.Helper()
	r.entries = runTicket(r.t, r.e, r.f, r.entries, r.ticket(lane), out)
	last := r.entries[len(r.entries)-1]
	res, _ := result.Decode(last.StepResult())
	return last.Decision(), res
}

func (r *roomRun) answer(lane, choice string) {
	r.entries = append(r.entries, domain.NewAnsweredEntry(domain.NewStamp(r.f.now(), 1, lane, 0), `{"question":"`+wrap.RoomQuestion+`","choice":"`+choice+`"}`))
}

func roomAsked(res *result.Step) bool {
	return res != nil && len(res.Questions) == 1 && res.Questions[0].ID == wrap.RoomQuestion
}

func TestTheRoomIsAskedOnlyWhenTwiceTheGrowthExceedsWhatIsLeft(t *testing.T) {
	for _, c := range []struct {
		left, growth int
		ask          bool
	}{{622, 590, true}, {622, 300, false}, {600, 300, false}, {599, 300, true}, {0, 0, false}} {
		r := newRoomRun(t, "t")
		decision, res := r.step("r1/t", roomDesign(c.left, c.growth, false, ""))
		if roomAsked(res) != c.ask || (decision == domain.GateAsk) != c.ask {
			t.Errorf("残り %d・見込み %d: %s %+v", c.left, c.growth, decision, res.Questions)
		}
	}
}

func TestTheGrowthOfOtherThemesOfTheRoundIsAddedUnlessTheyWereGivenUp(t *testing.T) {
	for _, gaveUp := range []bool{false, true} {
		r := newRoomRun(t, "t", "u")
		if _, res := r.step("r1/t", roomDesign(302, 100, false, "")); roomAsked(res) {
			t.Fatal("1つ目のテーマで問うた")
		}
		if gaveUp {
			r.step("r1/t/s1", func(o shape.Order) shape.Outcome {
				out := happy(o)
				out.Result.Questions = []result.Question{{ID: "q", Title: "問い"}}
				return out
			})
			r.entries = append(r.entries, domain.NewInstructionEntry(domain.NewStamp(r.f.now(), 1, "r1/t/s1", 1), domain.Abandon))
		}
		_, res := r.step("r1/u", roomDesign(302, 100, false, ""))
		if roomAsked(res) == gaveUp {
			t.Errorf("打ち切り %v: %+v", gaveUp, res.Questions)
		}
	}
}

func TestNoRoomQuestionIsAddedNextToAnotherReasonToStop(t *testing.T) {
	other := result.Question{ID: "other", Title: "別の問い"}
	for name, c := range map[string]func(shape.Order) shape.Outcome{
		"ほかの問い":   roomDesign(10, 100, false, "", other),
		"通らない設計":  roomDesign(10, 100, false, "citation"),
		"承認の無いDB": roomDesign(10, 100, true, ""),
	} {
		r := newRoomRun(t, "t")
		if _, res := r.step("r1/t", c); roomAsked(res) || len(res.Questions) > 1 {
			t.Errorf("%s: %+v", name, res.Questions)
		}
	}
}

func TestTheRoomIsAskedOnceForAThemeAndTheAnswerDoesNotApproveASchemaChange(t *testing.T) {
	for _, choice := range []string{"raised", "shrink", "proceed"} {
		r := newRoomRun(t, "t")
		if _, res := r.step("r1/t", roomDesign(10, 100, false, "")); !roomAsked(res) {
			t.Fatalf("%s: 問わない", choice)
		}
		r.answer("r1/t", choice)
		tk := r.ticket("r1/t")
		brief := roomSection(&result.Room{Limits: []result.Limit{{ID: "lines", Label: "行数", Value: 90, Limit: 100}}}, r.entries, tk.Lane)
		if !strings.Contains(brief, "人の答え") || strings.Contains(brief, "収まる設計にやり直す。") != (choice == "shrink") {
			t.Errorf("%s: 依頼文の節 %q", choice, brief)
		}
		if decision, _ := r.step("r1/t", roomDesign(10, 100, true, "")); decision != domain.GateRedo {
			t.Errorf("%s: DB の形の変更が承認なしで %s", choice, decision)
		}
		if decision, res := r.step("r1/t", roomDesign(10, 100, false, "")); decision != domain.GatePass || roomAsked(res) {
			t.Errorf("%s: やり直しで %s %+v", choice, decision, res.Questions)
		}
		r.step("r1/t/s1", func(o shape.Order) shape.Outcome {
			out := happy(o)
			out.Result.Implement = &result.Implement{Defect: "d.go も直す"}
			return out
		})
		if decision, res := r.step("r1/t", roomDesign(10, 100, false, "")); decision != domain.GatePass || roomAsked(res) {
			t.Errorf("%s: 実装から戻った後 %s %+v", choice, decision, res.Questions)
		}
	}
}

func TestAThemeWithoutAMeasuredRoomIsNotAsked(t *testing.T) {
	for name, room := range map[string]*result.Room{"コマンドが無い": nil, "数えられない": {Skipped: "読めない"}} {
		r := newRoomRun(t, "t")
		_, res := r.step("r1/t", func(o shape.Order) shape.Outcome {
			out := happy(o)
			out.Result.Design.Room = room
			out.Result.Design.Growth = []result.Growth{{ID: "lines", Amount: 100}}
			return out
		})
		if roomAsked(res) {
			t.Errorf("%s: 問うた", name)
		}
	}
}

func TestTheRoomQuestionSaysInPlainWordsWhatIsShortInBothLanguages(t *testing.T) {
	one := wrap.RoomShort{Label: "行数", Value: 17378, Limit: 18000, Mine: 590, Fix: 590, Other: 0, Short: 558}
	two := wrap.RoomShort{Label: "道具の行数", Value: 90, Limit: 100, Mine: 6, Fix: 6, Other: 4, Short: 6}
	for _, c := range []struct {
		language message.Language
		title    string
		shorts   []wrap.RoomShort
		premise  string
	}{
		{message.Japanese, "上限の残りが足りません。どうしますか", []wrap.RoomShort{one},
			"「行数」は今 17378・上限 18000。このテーマの見込み 590、直しの分 590、ほかのテーマの分 0 で、558 足りません。"},
		{message.Japanese, "上限の残りが足りません。どうしますか", []wrap.RoomShort{one, two},
			"「行数」は今 17378・上限 18000。このテーマの見込み 590、直しの分 590、ほかのテーマの分 0 で、558 足りません。\n" +
				"「道具の行数」は今 90・上限 100。このテーマの見込み 6、直しの分 6、ほかのテーマの分 4 で、6 足りません。"},
		{message.English, "There is not enough room under the limits. What now?", []wrap.RoomShort{one},
			`"行数": now 17378, limit 18000. This theme's estimate 590, review fixes 590, other themes 0; short by 558.`},
		{message.English, "There is not enough room under the limits. What now?", []wrap.RoomShort{one, two},
			`"行数": now 17378, limit 18000. This theme's estimate 590, review fixes 590, other themes 0; short by 558.` + "\n" +
				`"道具の行数": now 90, limit 100. This theme's estimate 6, review fixes 6, other themes 4; short by 6.`},
	} {
		q := wrap.AskRoom(c.language, c.shorts)
		if q.Title != c.title || q.Premise != c.premise || len(q.Choices) != 3 {
			t.Errorf("%s: %+v", c.language, q)
		}
	}
}

func TestTheShortagesOfTheQuestionCountTheReviewFixesAndTheOtherThemes(t *testing.T) {
	r := newRoomRun(t, "t", "u")
	r.step("r1/t", roomDesign(302, 100, false, ""))
	_, res := r.step("r1/u", roomDesign(302, 100, false, ""))
	want := "「行数」は今 17698・上限 18000。このテーマの見込み 100、直しの分 100、ほかのテーマの分 200 で、98 足りません。"
	if !roomAsked(res) || res.Questions[0].Premise != want {
		t.Errorf("%+v", res.Questions)
	}
}
