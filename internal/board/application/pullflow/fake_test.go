//declscope:core

package pullflow

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const fakeRepo = "o/r"

var (
	errFake = fmt.Errorf("偽の口の失敗: %w", ErrRefused)
	errLost = errors.New("偽の口の返事が無い")
)

type fakeGitHub struct {
	pulls      map[int]*boardview.Pull
	checks     map[string]pulls.Checks
	patches    map[string]string
	down       map[int]bool
	merge      func(number int) error
	setDraft   func(number int, draft bool) error
	checksDown bool
	calls      []string
	merges     []string
	around     func() func()
}

func (g *fakeGitHub) Fresh(repo string, number int) (boardview.Pull, bool) {
	defer g.around()()
	g.calls = append(g.calls, "fresh "+strconv.Itoa(number))
	pull := g.pulls[number]
	if pull == nil || g.down[number] || pull.Repo != repo {
		return boardview.Pull{}, false
	}
	return *pull, true
}

func (g *fakeGitHub) Checks(_, head string) (pulls.Checks, bool) {
	defer g.around()()
	g.calls = append(g.calls, "checks "+head)
	if got, ok := g.checks[head]; ok {
		return got, !g.checksDown
	}
	return pulls.ChecksPassed, !g.checksDown
}

func (g *fakeGitHub) Patch(_, base, head string) string {
	defer g.around()()
	g.calls = append(g.calls, "patch "+base+" "+head)
	if base == "" {
		return ""
	}
	return g.patches[head]
}

func (g *fakeGitHub) SetDraft(_ string, number int, draft bool) error {
	g.calls = append(g.calls, fmt.Sprintf("draft %d %v", number, draft))
	if g.setDraft != nil {
		return g.setDraft(number, draft)
	}
	g.pulls[number].Draft = draft
	return nil
}

func (g *fakeGitHub) Merge(_ string, number int, head string) error {
	defer g.around()()
	g.calls = append(g.calls, "merge "+strconv.Itoa(number))
	g.merges = append(g.merges, fmt.Sprintf("%d %s", number, head))
	if g.merge != nil {
		return g.merge(number)
	}
	g.pulls[number].State = string(pulls.StateMerged)
	return nil
}

type fakeRecord struct {
	marks    []pulls.Mark
	readErr  error
	writeErr error
	around   func() func()
}

// WHY: 取り込む先を書かずに足した行は、偽の PR と同じ main への行として返す
func (r *fakeRecord) Marks() ([]pulls.Mark, error) {
	defer r.around()()
	out := make([]pulls.Mark, 0, len(r.marks))
	for _, m := range r.marks {
		if m.Base() == "" {
			m = m.Into("main")
		}
		out = append(out, m)
	}
	return out, r.readErr
}

func (r *fakeRecord) Append(m pulls.Mark) error {
	if r.writeErr == nil {
		r.marks = append(r.marks, m)
	}
	return r.writeErr
}

type fakeWorld struct {
	flow    *Flow
	github  *fakeGitHub
	record  *fakeRecord
	themes  map[string]Theme
	needed  bool
	cancel  bool
	asked   []int
	now     domain.Instant
	waits   int
	onWait  func()
	onAsked func()

	event     func()
	happening bool
}

// WHY: 呼ぶ前と返りを決めた後の2回起こす。後の1回が無いと、古い値を読んだ直後の切り替えを試せない
func (w *fakeWorld) around() func() {
	w.happen()
	return w.happen
}

// WHY: 出来事の中の操作もまた口を呼ぶので、出来事の最中は次を起こさない
func (w *fakeWorld) happen() {
	if w.event == nil || w.happening {
		return
	}
	w.happening = true
	defer func() { w.happening = false }()
	w.event()
}

func newFakeWorld() *fakeWorld {
	w := &fakeWorld{
		github: &fakeGitHub{pulls: map[int]*boardview.Pull{}, checks: map[string]pulls.Checks{},
			patches: map[string]string{}, down: map[int]bool{}},
		record: &fakeRecord{}, themes: map[string]Theme{}, now: 1000,
	}
	w.github.around, w.record.around = w.around, w.around
	w.flow = &Flow{
		GitHub: w.github,
		Record: w.record,
		Theme: func(_, lane string) (Theme, bool) {
			defer w.around()()
			theme, ok := w.themes[lane]
			return theme, ok
		},
		Needed: func(string) bool {
			defer w.around()()
			return w.needed
		},
		Confirm: func(_ context.Context, count int) bool {
			w.asked = append(w.asked, count)
			if w.onAsked != nil {
				w.onAsked()
			}
			return !w.cancel
		},
		Now: func() domain.Instant { return w.now },
		Wait: func(ctx context.Context, span domain.Span) error {
			defer w.around()()
			w.waits++
			w.now = w.now.Add(span)
			if w.onWait != nil {
				w.onWait()
			}
			return ctx.Err()
		},
	}
	return w
}

func fakeHead(number int) string { return "h" + strconv.Itoa(number) }

func (w *fakeWorld) theme(lane string, numbers ...int) Request {
	asked := Request{Loop: "l", Lane: lane}
	for _, n := range numbers {
		w.github.pulls[n] = &boardview.Pull{Repo: fakeRepo, Number: n, State: "open", Conflict: "none",
			Checks: "passed", Head: fakeHead(n), Base: "main"}
		asked.Pulls = append(asked.Pulls, Seen{Repo: fakeRepo, Number: n, Base: "main", Head: fakeHead(n)})
	}
	w.themes[lane] = Theme{Repo: fakeRepo, Numbers: numbers, Waiting: true}
	return asked
}

func (w *fakeWorld) run(requests ...Request) []pulls.Result {
	if !w.flow.Begin(requests) {
		return nil
	}
	w.flow.Run(context.Background())
	var out []pulls.Result
	for _, one := range w.flow.Merging().Items {
		out = append(out, one.Result)
	}
	return out
}
