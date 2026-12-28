//declscope:core

package engine

import (
	"context"
	"errors"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type fakeFiles struct {
	outcomes map[string]shape.Outcome
	orders   map[string]shape.Order
	guardErr error
	at       domain.Instant
}

func newFakeFiles() *fakeFiles {
	return &fakeFiles{outcomes: map[string]shape.Outcome{}, orders: map[string]shape.Order{}, at: 1000}
}

func (f *fakeFiles) Read(path string) (shape.Outcome, domain.Instant, error) {
	o, ok := f.outcomes[path]
	if !ok {
		return shape.Outcome{}, 0, errors.New("結果のファイルが無い")
	}
	return o, 0, nil
}

func (f *fakeFiles) Write(path string, o shape.Order, _ domain.Instant) error {
	f.orders[path] = o
	return nil
}

func (f *fakeFiles) Install(context.Context) error { return f.guardErr }

func (f *fakeFiles) now() domain.Instant {
	f.at += 1000
	return f.at
}

func mustTickets(t *testing.T, e *Engine, entries []domain.Entry) []Ticket {
	t.Helper()
	tickets, err := e.Tickets(entries, 0)
	if err != nil {
		t.Fatal(err)
	}
	return tickets
}

func testEngine(f *fakeFiles) *Engine {
	opts := Options{Loop: "/loop", Project: "/proj", Worktrees: "/wt", Prefix: "p-", AdoptCap: 2,
		Models: map[domain.StepID]string{domain.StepImplement: "sonnet", domain.StepReview: "codex"}, Fallback: "fable"}
	return NewEngine(opts, f, f, f, f.now)
}

func runTicket(t *testing.T, e *Engine, f *fakeFiles, entries []domain.Entry, tk Ticket, out func(shape.Order) shape.Outcome) []domain.Entry {
	t.Helper()
	rec, _ := domain.FoldRecord(entries)
	token := rec.Lane(tk.Lane).Token() + 1
	stamp := domain.NewStamp(f.now(), tk.Round, tk.Lane, token)
	entries = append(entries, domain.NewIssuedEntry(stamp, tk.Run, stamp.At().Add(domain.Minute)).WithSeat(tk.Model, tk.Seat),
		domain.NewSpawnedEntry(stamp, domain.NewGroup(9, "s")))
	orderPath, resultPath, err := e.Order(tk, token, stamp.At().Add(domain.Minute))
	if err != nil {
		t.Fatal(err)
	}
	f.outcomes[resultPath] = out(f.orders[orderPath])
	made, err := e.Record(context.Background(), entries, tk.Lane, token, resultPath)
	if err != nil {
		t.Fatalf("%s: %v", tk.Lane, err)
	}
	all := append(entries, made...)
	if _, refused := domain.FoldRecord(all); len(refused) > 0 {
		t.Fatalf("レーンの畳みが行を断った: %v", refused)
	}
	return all
}

func happy(o shape.Order) shape.Outcome {
	out := shape.Outcome{Lane: o.Lane, Token: o.Token, Step: o.Step, Reason: domain.ReplyRecorded, Usage: domain.NewUsage(1, 2, 3)}
	r := &result.Step{}
	switch o.Step {
	case domain.StepIntake:
		r.Intake = &result.Intake{Requests: []result.Request{{ID: "q1", Title: "要求", Source: "human", Verdict: "adopt", Theme: "t"}}}
	case domain.StepDesign:
		r.Design = &result.Design{Document: "d.md", Premises: []result.Premise{{Claim: "c"}}, Criteria: []result.Criterion{{ID: "a1", Text: "x", Verify: "試験"}},
			Slices: []result.SlicePlan{{ID: "s1", Files: []string{"a.go"}, Criteria: []string{"a1"}}}}
	case domain.StepImplement:
		r.Implement = &result.Implement{Commits: []string{"c1"}, Files: []string{"a.go"}, Merged: true}
	case domain.StepCheck:
		out.Usage = domain.NewMissingUsage("engine_step")
		out.Checks = []shape.CheckResult{{Check: "G1", Tree: "T1", Passed: true, Took: 5}}
		r.Check = &result.Check{Tree: "T1", Passed: true}
	case domain.StepReview:
		r.Review = &result.Review{}
	case domain.StepAccept:
		r.Accept = &result.Accept{Criteria: []result.CriterionVerdict{{ID: "a1", Verdict: "met", Evidence: "e"}}}
	case domain.StepPublish:
		out.Usage = domain.NewMissingUsage("engine_step")
		r.Publish = &result.Publish{Number: 1, State: "draft", Head: "h", Tree: "T1"}
	case domain.StepRetro:
		r.Retro = &result.Retro{Metrics: "m.md", Review: "r.md"}
	}
	out.Result = r
	return out
}

func TestAWholeRoundRunsThroughTheEightStepsAndClosesTheThemeLane(t *testing.T) {
	f := newFakeFiles()
	e := testEngine(f)
	entries := []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "d", 1)}
	var steps []domain.StepID
	for i := 0; i < 20; i++ {
		tickets, err := e.Tickets(entries, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(tickets) == 0 {
			break
		}
		tk := tickets[0]
		steps = append(steps, tk.Run.Step())
		entries = runTicket(t, e, f, entries, tk, happy)
	}
	want := []domain.StepID{domain.StepIntake, domain.StepDesign, domain.StepImplement, domain.StepCheck, domain.StepReview,
		domain.StepAccept, domain.StepPublish, domain.StepRetro}
	if len(steps) != len(want) {
		t.Fatalf("ステップの並び %v（期待 %v）", steps, want)
	}
	for i := range want {
		if steps[i] != want[i] {
			t.Fatalf("ステップの並び %v（期待 %v）", steps, want)
		}
	}
	rec, _ := domain.FoldRecord(entries)
	for _, lane := range []string{"r1/t", "r1/t/s1", "r1"} {
		if rec.Lane(lane).State() != domain.Closed {
			t.Errorf("%s が閉じていない: %s", lane, rec.Lane(lane).State())
		}
	}
	for _, en := range entries {
		if en.Kind() == domain.RunEnded && en.Usage() == (domain.Usage{}) {
			t.Errorf("トークンも取れない訳も無い実行の終わり: %s %s", en.Lane(), en.Run().Step())
		}
	}
}

func TestTicketsPlaceThemesInTheirWorktreesAndReviewOnTheIndependentSeat(t *testing.T) {
	f := newFakeFiles()
	e := testEngine(f)
	entries := []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "d", 1)}
	for i := 0; i < 4; i++ {
		tickets := mustTickets(t, e, entries)
		tk := tickets[0]
		switch tk.Run.Step() {
		case domain.StepIntake:
			if tk.Cwd != "/proj" || len(tk.Dirs) != 0 || tk.Seat != SeatMain {
				t.Fatalf("周のステップの券 %+v", tk)
			}
		case domain.StepImplement:
			if tk.Cwd != "/wt/p-"+wrap.LaneName("r1/t/s1") || tk.Model != "sonnet" || tk.Dirs[0] != tk.Cwd {
				t.Fatalf("スライスの券 %+v", tk)
			}
		}
		entries = runTicket(t, e, f, entries, tk, happy)
	}
	tickets := mustTickets(t, e, entries)
	if len(tickets) != 1 || tickets[0].Run.Step() != domain.StepReview || tickets[0].Seat != SeatIndependent || tickets[0].Model != "codex" ||
		tickets[0].Cwd != "/wt/p-"+wrap.LaneName("r1/t") {
		t.Fatalf("レビューの券 %+v", tickets)
	}
	limited := func(o shape.Order) shape.Outcome {
		return shape.Outcome{Lane: o.Lane, Token: o.Token, Step: o.Step, Reason: domain.UsageLimit, Usage: domain.NewMissingUsage("not_reported")}
	}
	entries = runTicket(t, e, f, entries, tickets[0], limited)
	last := entries[len(entries)-1]
	if last.Outcome() != domain.Deferred || last.WakeAt() != last.At() {
		t.Fatalf("独立レビューの席の上限は、待たずに代わりの席へ替える（明けの時刻が今）。%s %d（行の時刻 %d）", last.Outcome(), last.WakeAt(), last.At())
	}
	entries = append(entries, domain.NewWokeEntry(domain.NewStamp(f.now(), 1, "r1/t", 0)))
	tickets = mustTickets(t, e, entries)
	if len(tickets) != 1 || tickets[0].Seat != SeatFallback || tickets[0].Model != "fable" {
		t.Fatalf("上限の後の席 %+v", tickets)
	}
	entries = runTicket(t, e, f, entries, tickets[0], limited)
	last = entries[len(entries)-1]
	if last.Outcome() != domain.Deferred || last.WakeAt() <= last.At() {
		t.Fatalf("代わりの席の上限は待ちになる（明けの時刻が先）: %s %d（行の時刻 %d）", last.Outcome(), last.WakeAt(), last.At())
	}
	entries = append(entries, domain.NewWokeEntry(domain.NewStamp(f.now(), 1, "r1/t", 0)))
	tickets = mustTickets(t, e, entries)
	if len(tickets) != 1 || tickets[0].Seat != SeatIndependent || tickets[0].Model != "codex" {
		t.Fatalf("代わりの席の上限の後は独立レビューの席へ戻る %+v", tickets)
	}
}

func TestRecordRefusesAResultThatIsNotThisRun(t *testing.T) {
	f := newFakeFiles()
	e := testEngine(f)
	tickets := mustTickets(t, e, []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "d", 1)})
	stamp := domain.NewStamp(f.now(), 1, "r1", 1)
	entries := []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "d", 1), domain.NewIssuedEntry(stamp, tickets[0].Run, stamp.At().Add(domain.Minute))}
	if _, err := e.Record(context.Background(), entries, "r1", 1, "/none"); !errors.Is(err, ErrNoOutcome) {
		t.Fatalf("結果のファイルが無いのに %v", err)
	}
	f.outcomes["/other"] = shape.Outcome{Lane: "r1", Token: 2, Step: domain.StepIntake, Reason: domain.ReplyRecorded}
	if _, err := e.Record(context.Background(), entries, "r1", 1, "/other"); !errors.Is(err, ErrNoOutcome) {
		t.Fatalf("別の番号の結果なのに %v", err)
	}
	if _, err := e.Record(context.Background(), entries, "r1", 7, "/other"); !errors.Is(err, ErrNoOutcome) {
		t.Fatalf("始まりの無い番号なのに %v", err)
	}
}

func TestRefusedAndDeniedRepliesCarryTheirTextIntoTheNote(t *testing.T) {
	f := newFakeFiles()
	e := testEngine(f)
	entries := []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "d", 1)}
	tickets := mustTickets(t, e, entries)
	refused := func(o shape.Order) shape.Outcome {
		return shape.Outcome{Lane: o.Lane, Token: o.Token, Step: o.Step, Reason: domain.ReplyRefused, Refusal: []string{"欄が無い"}, Usage: domain.NewUsage(1, 1, 0)}
	}
	entries = runTicket(t, e, f, entries, tickets[0], refused)
	last := entries[len(entries)-1]
	if last.Reason() != domain.ReplyRefused || last.Note() != "欄が無い" || last.Usage().Missing() == "" {
		t.Fatalf("断りの行 %s %q %+v（モデルの無いトークンは取れない訳にする）", last.Reason(), last.Note(), last.Usage())
	}
	if err := e.InstallGuards(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.guardErr = errors.New("無い")
	if e.InstallGuards(context.Background()) == nil {
		t.Fatal("ガードの誤りを返さない")
	}
}

func TestHaltedLoopsGetNoTickets(t *testing.T) {
	e := testEngine(newFakeFiles())
	entries := []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "d", 1), domain.NewInstructionEntry(domain.NewStamp(2, 0, "", 0), domain.Halt)}
	if tickets := mustTickets(t, e, entries); len(tickets) != 0 {
		t.Fatalf("止めたのに券 %+v", tickets)
	}
}
