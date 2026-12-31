//declscope:core

package wrap

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: 替え玉は口ごとに1つの規則があるので、失敗させたい動きは欄で切り替える
type fakeWorktree struct {
	prepared  []string
	merged    map[string]bool
	conflicts map[string][]string
	commits   []string
	files     []string
	failMerge error
	revs      map[string]string
	changed   map[string][]string
	saved     map[string]bool
	history   []string
	starts    map[string]string
	touched   map[string]string
	takeIns   int
	local     map[string]bool
	remote    map[string]bool
	askErr    error
	messages  map[string]string
	fetches   int
	free      int64
	freeErr   error
	tree      string
}

func (f *fakeWorktree) FreeSpace(context.Context, string) (int64, error) { return f.free, f.freeErr }

func (f *fakeWorktree) Fetched(context.Context, string, string) (string, error) {
	f.fetches++
	return "", nil
}

func (f *fakeWorktree) Taken(_ context.Context, _, branch string) (bool, bool, error) {
	return f.local[branch], f.remote[branch], f.askErr
}

func (f *fakeWorktree) Prepare(_ context.Context, cwd, branch string, _ ...string) error {
	f.prepared = append(f.prepared, cwd+"@"+branch)
	return nil
}
func (f *fakeWorktree) Where(_, branch string) (string, error) { return "/theme/" + branch, nil }
func (f *fakeWorktree) Head(string) (string, error) {
	if len(f.history) > 0 {
		return f.history[len(f.history)-1], nil
	}
	return "head0", nil
}
func (f *fakeWorktree) Rev(_, ref string) (string, error) {
	if at, ok := f.revs[ref]; ok {
		return at, nil
	}
	return "rev-" + ref, nil
}
func (f *fakeWorktree) Tree(string) (string, error) {
	if f.tree != "" {
		return f.tree, nil
	}
	return "tree0", nil
}
func (f *fakeWorktree) Contains(string, string) bool { return false }
func (f *fakeWorktree) Ahead(ctx context.Context, cwd, start string, exclude ...string) ([]string, error) {
	return f.CommitsSince(ctx, cwd, start, exclude...)
}
func (f *fakeWorktree) CommitsSince(_ context.Context, _, start string, _ ...string) ([]string, error) {
	if f.history != nil {
		at := slices.Index(f.history, start)
		return append([]string(nil), f.history[at+1:]...), nil
	}
	return f.commits, nil
}
func (f *fakeWorktree) KeepStart(_, name, rev string) (string, error) {
	if f.starts == nil {
		f.starts = map[string]string{}
	}
	if _, ok := f.starts[name]; !ok {
		f.starts[name] = rev
	}
	return f.starts[name], nil
}
func (f *fakeWorktree) TakenIn(_ context.Context, _, start string) ([]string, error) {
	var out []string
	for _, c := range f.history[slices.Index(f.history, start)+1:] {
		if strings.HasPrefix(c, "merge-") {
			out = append(out, c)
		}
	}
	return out, nil
}
func (f *fakeWorktree) MergeApart(ctx context.Context, cwd, from, message string) ([]string, error) {
	return f.MergeInto(ctx, cwd, from, message)
}
func (f *fakeWorktree) ChangedSince(_, start string) ([]string, error) {
	if f.touched != nil {
		from := strings.TrimPrefix(strings.SplitN(start, "+", 2)[0], "tree(")
		var out []string
		for _, c := range f.history[slices.Index(f.history, from)+1:] {
			if file, ok := f.touched[c]; ok && !slices.Contains(out, file) {
				out = append(out, file)
			}
		}
		return out, nil
	}
	if files, ok := f.changed[start]; ok {
		return files, nil
	}
	return f.files, nil
}
func (f *fakeWorktree) Exists(cwd, path string) bool    { return f.saved[cwd+":"+path] }
func (f *fakeWorktree) Committed(cwd, path string) bool { return f.saved[cwd+":"+path] }
func (f *fakeWorktree) MergedTree(_ context.Context, _, a, b string) (string, error) {
	return "tree(" + a + "+" + b + ")", nil
}
func (f *fakeWorktree) MergeInto(_ context.Context, cwd, from string, message ...string) ([]string, error) {
	if f.failMerge != nil {
		return nil, f.failMerge
	}
	if f.merged == nil {
		f.merged, f.messages = map[string]bool{}, map[string]string{}
	}
	key := cwd + "<-" + from
	f.messages[key] = strings.Join(message, "")
	if c := f.conflicts[key]; len(c) > 0 {
		return c, nil
	}
	if f.takeIns > 0 {
		f.takeIns--
		f.history = append(f.history, fmt.Sprintf("merge-%d", len(f.history)))
	}
	f.merged[key] = true
	return nil, nil
}

type fakePublisher struct {
	number         int
	state          string
	creates        int
	pushes         int
	bodies         []string
	title          string
	crashAfterPush bool
	refuse         string
	onPublish      func()
	onCI           func()
	ci             []shape.CIState
	asked          []string
	log            string
	ciErrors       int
	reruns         []int64
}

func (f *fakePublisher) Rerun(_ context.Context, run int64) error {
	f.reruns = append(f.reruns, run)
	return nil
}

func (f *fakePublisher) CI(_ context.Context, sha string) (shape.CIState, error) {
	f.asked = append(f.asked, sha)
	if f.onCI != nil {
		f.onCI()
	}
	if len(f.asked) <= f.ciErrors {
		return shape.CIState{}, errors.New("GitHub につながらない")
	}
	if len(f.ci) == 0 {
		return shape.CIState{Checks: []shape.CICheck{{Name: "check", Done: true}}, Runs: []shape.CIRun{{ID: 1, Name: "ci", Done: true, Attempt: 1}}}, nil
	}
	return f.ci[min(len(f.asked), len(f.ci))-1], nil
}

func (f *fakePublisher) FailedLog(context.Context, int64) (string, error) { return f.log, nil }

func (f *fakePublisher) Pull(context.Context, string) (int, string, string, error) {
	return f.number, f.state, "head0", nil
}

func (f *fakePublisher) Publish(_ context.Context, _, title, body string, existingOnly bool) (int, error) {
	f.title = title
	if f.refuse != "" {
		return 0, &RefusedError{Text: f.refuse}
	}
	if f.onPublish != nil {
		f.onPublish()
	}
	finished := f.state == "merged" || f.state == "closed"
	if finished && existingOnly {
		return 0, &RefusedError{Text: "開いている PR がもう無い"}
	}
	f.pushes++
	if f.number == 0 || finished {
		f.creates++
		f.number, f.state = 7, "draft"
		f.bodies = append(f.bodies, body)
	}
	if f.crashAfterPush {
		return 0, errors.New("落ちた")
	}
	return f.number, nil
}

type fakeChecks struct {
	planned       []string
	fullRunReason string
	failing       map[string]bool
	ran           []string
	planErr       error
	guard         func(commit, over string, g result.Guard, n int) (bool, error)
	guarded       []string
	lint          func(commit, over string, l result.Lint, n int) (bool, error)
	linted        []string
	onRun         func()
	answer        func(check string) (bool, error)
}

func (f *fakeChecks) Lint(_ context.Context, commit, over string, l result.Lint) (bool, error) {
	f.linted = append(f.linted, commit+"+"+over+":"+l.Rule)
	if f.lint == nil {
		return false, errors.New("lint の替え玉が無い")
	}
	return f.lint(commit, over, l, len(f.linted))
}

func (f *fakeChecks) Guard(_ context.Context, commit, over string, g result.Guard) (bool, error) {
	f.guarded = append(f.guarded, commit+"+"+over+":"+g.Name)
	if f.guard == nil {
		return false, errors.New("ガードの替え玉が無い")
	}
	return f.guard(commit, over, g, len(f.guarded))
}

func (f *fakeChecks) Plan(context.Context, string) ([]string, string, error) {
	return f.planned, f.fullRunReason, f.planErr
}
func (f *fakeChecks) Run(_ context.Context, _, check string) (bool, domain.Span, error) {
	f.ran = append(f.ran, check)
	if f.onRun != nil {
		f.onRun()
	}
	if f.answer != nil {
		passed, err := f.answer(check)
		return passed, 5, err
	}
	if f.failing[check] {
		return false, 5, fmt.Errorf("終了コード 1")
	}
	return true, 5, nil
}

type fakeAgent struct {
	reply string
	usage domain.Usage
	err   error
	calls int
	brief string
	onRun func()
}

func (f *fakeAgent) Run(_ context.Context, _, _, _, brief string) (string, domain.Usage, error) {
	f.calls++
	f.brief = brief
	if f.onRun != nil {
		f.onRun()
	}
	return f.reply, f.usage, f.err
}

type fakeFormal struct {
	skip                      string
	expired, finished, passed bool
	names                     []string
	until                     domain.Instant
	stopped                   int
	left                      string
}

func (f *fakeFormal) Left(context.Context, string) string { return f.left }

func (f *fakeFormal) Open(_ context.Context, _, name string, until domain.Instant) (shape.Formal, string) {
	f.names, f.until = append(f.names, name), until
	if f.skip != "" {
		return shape.Formal{}, f.skip
	}
	return shape.Formal{Dir: "/formal/" + name, Watch: func(agent func()) bool { agent(); f.stopped++; return f.expired },
		Outputs: func(string) (bool, bool) { return f.finished, f.passed }}, ""
}

type fakeRoom struct {
	limits  []result.Limit
	failure error
	calls   int
}

func (f *fakeRoom) Measure(context.Context, string) ([]result.Limit, error) {
	f.calls++
	return f.limits, f.failure
}

type fakeOutcomes struct {
	wrote map[string]shape.Outcome
	fail  error
}

func (f *fakeOutcomes) Write(path string, o shape.Outcome) error {
	if f.fail != nil {
		return f.fail
	}
	if f.wrote == nil {
		f.wrote = map[string]shape.Outcome{}
	}
	f.wrote[path] = o
	return nil
}

type rig struct {
	wt     *fakeWorktree
	pub    *fakePublisher
	chk    *fakeChecks
	ag     *fakeAgent
	out    *fakeOutcomes
	deps   Deps
	now    domain.Instant
	waited int
}

func newRig(entries []domain.Entry, reply *result.Step, problems []string) *rig {
	r := &rig{wt: &fakeWorktree{revs: map[string]string{"main": "main"}}, pub: &fakePublisher{}, chk: &fakeChecks{}, ag: &fakeAgent{reply: "返答", usage: domain.NewUsage(1, 2, 3)}, out: &fakeOutcomes{}}
	r.deps = Deps{
		Worktree: r.wt, Publisher: r.pub, Checks: r.chk, Agent: r.ag, Outcomes: r.out,
		CheckReply:  func(domain.StepID, string) (*result.Step, []string) { return reply, problems },
		RenderBrief: func(id domain.StepID, in BriefInputs) (string, error) { return "依頼文 " + string(id), nil },
		Entries:     func() ([]domain.Entry, error) { return entries, nil },
		ReadOutcome: func(path string) (shape.Outcome, domain.Instant, error) {
			o, ok := r.out.wrote[path]
			if !ok {
				return shape.Outcome{}, 0, errors.New("結果のファイルが無い")
			}
			return o, 0, nil
		},
		Declared: func([]domain.Entry, int, string, string) []string { return nil },
		MainRef:  "main",
		FreeSlot: func() {},
		Now:      func() domain.Instant { return r.now },
		Wait: func(ctx context.Context, d domain.Span) error {
			r.now += domain.Instant(d)
			r.waited++
			return ctx.Err()
		},
	}
	return r
}

func orderFor(step domain.StepID) shape.Order {
	return shape.Order{Round: 1, Lane: "r1/t", Token: 4, Step: step, Theme: "t", Attempt: 1, Cwd: "/w", ResultPath: "/out/" + string(step), Model: "m"}
}
