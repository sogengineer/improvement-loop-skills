//declscope:core

package engine

import (
	"encoding/json"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type movingHead struct{ head string }

func (m *movingHead) read() (string, error) { return m.head, nil }

func wiringText(t *testing.T, r result.Step) string {
	t.Helper()
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func wiringEnd(t *testing.T, lane string, id domain.StepID, d domain.GateDecision, at domain.Instant, text string) domain.Entry {
	t.Helper()
	e, err := domain.NewJudgedEntry(domain.NewStamp(at, 1, lane, int64(at)), domain.NewRun(id, domain.NewTarget("t", ""), 1), d, false, text)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestAnswersGoOnlyIntoTheAskedStep(t *testing.T) {
	raw, err := json.Marshal(result.Answer{Question: "q1", Choice: "keep"})
	if err != nil {
		t.Fatal(err)
	}
	lane := "r1/t"
	entries := make([]domain.Entry, 0, 8)
	entries = append(entries,
		wiringEnd(t, lane, domain.StepReview, domain.GateAsk, 1, "{}"),
		domain.NewAnsweredEntry(domain.NewStamp(2, 1, lane, 0), string(raw)),
		wiringEnd(t, lane, domain.StepReview, domain.GateBack, 3, "{}"),
		wiringEnd(t, lane, domain.StepImplement, domain.GatePass, 4, "{}"))
	if got := answers(entries, lane, domain.StepReview); len(got) != 1 || got[0].Choice != "keep" {
		t.Fatalf("レビューの依頼文に答えが無い: %+v", got)
	}
	if got := answers(entries, lane, domain.StepImplement); len(got) != 0 {
		t.Fatalf("問うていない実装の依頼文に答えが入った: %+v", got)
	}
	other, err := json.Marshal(result.Answer{Question: "q2", Choice: "drop"})
	if err != nil {
		t.Fatal(err)
	}
	entries = append(entries, wiringEnd(t, lane, domain.StepImplement, domain.GateAsk, 6, "{}"), domain.NewAnsweredEntry(domain.NewStamp(7, 1, lane, 0), string(other)))
	if got := answers(entries, lane, domain.StepReview); len(got) != 1 || got[0].Choice != "keep" {
		t.Fatalf("あとで問うた実装の答えがレビューの依頼文に混ざった: %+v", got)
	}
	entries = append(entries, wiringEnd(t, lane, domain.StepReview, domain.GatePass, 8, "{}"))
	if got := answers(entries, lane, domain.StepReview); len(got) != 0 {
		t.Fatalf("レビューが通った後も答えが残った: %+v", got)
	}
}

func TestMainMovingAfterThePullStartsAMergeLane(t *testing.T) {
	f := newFakeFiles()
	m := &movingHead{head: "M1"}
	e := testEngine(f).WithMain(m.read)
	state := "draft"
	out := func(o shape.Order) shape.Outcome {
		r := happy(o)
		if o.Step == domain.StepPublish {
			r.Result.Publish.MainHead, r.Result.Publish.State = m.head, state
		}
		return r
	}
	entries := []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "d", 1)}
	var merged bool
	for i := 0; i < 20; i++ {
		tickets := mustTickets(t, e, entries)
		if len(tickets) == 0 {
			break
		}
		tk := tickets[0]
		for _, x := range tickets {
			if x.Lane == "r1/t/main-1" {
				tk, merged, state = x, true, "merged"
			}
		}
		if tk.Run.Step() == domain.StepRetro && !merged {
			m.head = "M2"
			continue
		}
		entries = runTicket(t, e, f, entries, tk, out)
	}
	rec, _ := domain.FoldRecord(entries)
	if !merged || rec.Lane("r1/t/main-1").State() != domain.Closed || rec.Lane("r1").State() != domain.Closed {
		t.Fatalf("main が動いた後の取り込みのレーンが起きて閉じない: %v %s", merged, rec.Lane("r1/t/main-1").State())
	}
}

func TestMergeLaneOfAnEarlierRoundIsJudgedOnItsOwnTheme(t *testing.T) {
	f := newFakeFiles()
	m := &movingHead{head: "M1"}
	e := testEngine(f).WithMain(m.read)
	out := func(o shape.Order) shape.Outcome {
		r := happy(o)
		switch {
		case o.Lane == "r2/t" && o.Step == domain.StepDesign:
			r.Result.Questions = []result.Question{{ID: "q1", Kind: "decision", Title: "待つ"}}
		case o.Lane == "r1/t/main-1" && o.Step == domain.StepCheck:
			r.Checks[0].Tree, r.Result.Check.Tree = "T9", "T9"
		case o.Step == domain.StepPublish:
			r.Result.Publish.MainHead = m.head
			if o.Lane == "r1/t/main-1" {
				r.Result.Publish.Tree = "T9"
			}
		}
		return r
	}
	entries := []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "d", 2)}
	for i := 0; i < 30; i++ {
		tickets := mustTickets(t, e, entries)
		if len(tickets) == 0 {
			if m.head == "M2" {
				break
			}
			m.head = "M2"
			continue
		}
		entries = runTicket(t, e, f, entries, tickets[0], out)
	}
	rec, _ := domain.FoldRecord(entries)
	lane := rec.Lane("r1/t/main-1")
	if lane.State() != domain.Closed || lane.TriesAt(domain.StepPublish) != 0 {
		t.Fatalf("前の周の取り込みのレーンが閉じない・公開の試行が数えられた: %s %d", lane.State(), lane.TriesAt(domain.StepPublish))
	}
	moved := false
	for _, en := range entries {
		moved = moved || (en.Lane() == "r1/t/main-1" && en.MovedTree())
	}
	if !moved {
		t.Fatal("main の取り込みで変わった木の公開に、数えない印が無い")
	}
}
