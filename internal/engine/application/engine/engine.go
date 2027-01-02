//declscope:core

package engine

import (
	"context"
	"maps"
	"path/filepath"
	"strings"
	"sync"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/reply"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	SeatMain        = "main"
	SeatIndependent = "independent"
	SeatFallback    = "fallback"
)

const stepsDir = "steps"

var ErrNoOutcome = message.Errorf("結果のファイルが無いか、この実行の物でない", "There is no result file, or it does not belong to this run")

// WHY: ランナーは Error() の字を note に残すので、ここでループの言語の字にする
func (e *Engine) spokenError(err error) error {
	if err == nil {
		return nil
	}
	return message.Localize(err, e.opts.Language)
}

type Ticket struct {
	Lane   string
	Round  int
	Run    domain.Run
	Model  string
	Seat   string
	Cwd    string
	Dirs   []string
	Branch string
}

type Options struct {
	Loop      string
	Project   string
	Worktrees string
	Prefix    string
	AdoptCap  int
	Models    map[domain.StepID]string
	Fallback  string
	Language  message.Language
}

// WHY: mu は、追い（Follow）が残す聞いた PR の状態・main を取った時刻・取れなかった文を、券と記録から読むときに守る
type Engine struct {
	opts      Options
	outcomes  OutcomeReader
	orders    OrderWriter
	guards    GuardPort
	now       func() domain.Instant
	main      func() (string, error)
	ready     func() error
	follow    FollowOptions
	mu        sync.Mutex
	fetchedAt domain.Instant
	pulledAt  domain.Instant
	pulled    map[string]string
	fetchNote string
}

// WHY: Now だけの口にすると runner の時計の替え玉も当たり、替え玉は口ごとに1つの検査で落ちる
func NewEngine(opts Options, outcomes OutcomeReader, orders OrderWriter, guards GuardPort, now func() domain.Instant) *Engine {
	return &Engine{opts: opts, outcomes: outcomes, orders: orders, guards: guards, now: now, pulled: map[string]string{}}
}

// WHY: main の先頭は記録に無い。使い回すと、main が動いても取り込みのレーンが起きない
func (e *Engine) WithMain(read func() (string, error)) *Engine {
	e.main = read
	return e
}

// WHY: 読めなければ空（取り込みのレーンを起こさないだけで、ほかの券は止めない）
func (e *Engine) mainHead() string {
	if e.main == nil {
		return ""
	}
	head, err := e.main()
	if err != nil {
		return ""
	}
	return head
}

// WHY: 検査の決め方が無いまま回すと、包みが結果を書けず「返答なし」を繰り返すので、先に点検する
func (e *Engine) InstallGuards(ctx context.Context) error {
	if e.ready != nil {
		if err := e.ready(); err != nil {
			return e.spokenError(err)
		}
	}
	return e.guards.Install(ctx)
}

func (e *Engine) WithReady(ready func() error) *Engine {
	e.ready = ready
	return e
}

// WHY: ここで GitHub に聞くと券出しが通信で待たされるので、聞くのは Follow にする
func (e *Engine) Tickets(entries []domain.Entry, now domain.Instant) ([]Ticket, error) {
	rec, _ := domain.FoldRecord(entries)
	if rec.Halted() || rec.Stall() != "" {
		return nil, nil
	}
	folded := progress.FoldWith(entries, Readings)
	if followExpired(folded, entries, now) {
		return nil, nil
	}
	lanes := func(name string) (bool, bool) {
		l := rec.Lane(name)
		return l.State() == domain.Pending && !l.Open(), l.State() == domain.Escalated
	}
	e.mu.Lock()
	pulled := maps.Clone(e.pulled)
	e.mu.Unlock()
	p := folded.WithMain(e.mainHead()).WithPulled(pulled)
	starts := step.Next(p, lanes)
	out := make([]Ticket, 0, len(starts))
	for _, s := range starts {
		out = append(out, e.ticket(p, s, rec.Lane(s.Lane())))
	}
	return out, nil
}

func (e *Engine) ticket(p progress.Progress, s step.Start, lane domain.Lane) Ticket {
	id := s.Run().Step()
	model, seat := e.opts.Models[id], SeatMain
	if id == domain.StepReview {
		seat = SeatIndependent
		// WHY: 「もう一度」は再スケジュールの数を0に戻すので、数を見ないと前の上限の続きで代わりの席になる
		if lane.LastEnd() == domain.UsageLimit && lane.Seat() == SeatIndependent && e.opts.Fallback != "" && lane.Rescheduled() > 0 || e.silent(lane) {
			model, seat = e.opts.Fallback, SeatFallback
		}
	}
	t := Ticket{Lane: s.Lane(), Round: s.Round(), Run: s.Run(), Model: model, Seat: seat, Cwd: e.opts.Project}
	if theme := s.Run().Target().Theme(); theme != "" {
		work := progress.ThemeLane(s.Round(), theme)
		if slice := s.Run().Target().Slice(); slice != "" && id == domain.StepImplement {
			work = progress.SliceLane(s.Round(), theme, slice)
		}
		found, _ := p.Theme(s.Round(), theme)
		t.Branch = found.Branch()
		t.Cwd = filepath.Join(e.opts.Worktrees, e.opts.Prefix+wrap.LaneName(work))
		t.Dirs = []string{t.Cwd}
	}
	return t
}

func (e *Engine) Order(t Ticket, token int64, leaseUntil domain.Instant) (string, string, error) {
	steps := filepath.Join(e.opts.Loop, stepsDir)
	path, resultPath := wrap.StepFile(steps, t.Lane, token, ".order.json"), wrap.StepFile(steps, t.Lane, token, wrap.ResultSuffix)
	o := shape.Order{Loop: e.opts.Loop, Project: e.opts.Project, Round: t.Round, Lane: t.Lane, Token: token, Step: t.Run.Step(),
		Theme: t.Run.Target().Theme(), Slice: t.Run.Target().Slice(), Attempt: t.Run.Attempt(), Model: t.Model, Seat: t.Seat,
		Cwd: t.Cwd, Dirs: t.Dirs, Branch: t.Branch, ResultPath: resultPath}
	if err := e.orders.Write(path, o, leaseUntil); err != nil {
		return "", "", e.spokenError(message.Errorf("包みの入力を書けない: %w", "Cannot write the step input: %w", err))
	}
	return path, resultPath, nil
}

// WHY: 検査の行を足さずに判定すると、検査のステップの木が取れない
func (e *Engine) Record(_ context.Context, entries []domain.Entry, lane string, token int64, resultPath string) ([]domain.Entry, error) {
	made, err := e.recordOutcome(entries, lane, token, resultPath)
	return made, e.spokenError(err)
}

func (e *Engine) recordOutcome(entries []domain.Entry, lane string, token int64, resultPath string) ([]domain.Entry, error) {
	issued := issuedOf(entries, lane, token)
	if issued == nil {
		return nil, message.Errorf("%w: レーン %s の番号 %d の始まりが記録に無い", "%w: the record has no start of lane %s number %d", ErrNoOutcome, lane, token)
	}
	out, wake, err := e.outcomes.Read(resultPath)
	if err != nil {
		return nil, message.Errorf("%w: %w", "%w: %w", ErrNoOutcome, err)
	}
	if out.Lane != lane || out.Token != token || out.Step != issued.Run().Step() {
		return nil, message.Errorf("%w: 結果はレーン %s の番号 %d の %s の物", "%w: the result belongs to lane %s number %d step %s", ErrNoOutcome, out.Lane, out.Token, out.Step)
	}
	stamp := domain.NewStamp(e.now(), issued.Round(), lane, token)
	made := make([]domain.Entry, 0, len(out.Checks)+1)
	for _, c := range out.Checks {
		made = append(made, domain.NewCheckRanEntry(stamp, c.Check, c.Tree, c.Passed, c.Took, c.FullRunReason))
	}
	end, err := e.ended(stamp, *issued, out, wake, append(append([]domain.Entry(nil), entries...), made...))
	if err != nil {
		return nil, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	ended := e.HandOver(end.WithSeat(issued.Model(), issued.Seat()).WithUsage(e.usageOf(out, *issued)), issued.Seat())
	return append(made, e.withFetchNote(ended)), nil
}

func (e *Engine) ended(stamp domain.Stamp, issued domain.Entry, out shape.Outcome, wake domain.Instant, entries []domain.Entry) (*domain.Entry, error) {
	run := issued.Run()
	switch out.Reason {
	case domain.ReplyRecorded:
		if out.Result == nil {
			note := message.New("結果のファイルに結果が無い", "The result file has no result").In(e.opts.Language)
			return entryOf(domain.NewReapedEntry(stamp, run, domain.NoReply, false).WithNote(note)), nil
		}
		p := progress.FoldWith(entries, Readings).Upto(stamp.Round())
		res := *out.Result
		v := step.Judge(run, p, replyFacts(run, &res, e.opts.AdoptCap, p))
		// WHY: 上限の問いは結果を記録する所で足す。1件ずつ通るので、同時に設計したテーマの見込みも見える
		if run.Step() == domain.StepDesign && v.Decision() == domain.GatePass && res.Design != nil {
			if q, ok := roomQuestion(e.opts.Language, p, entries, stamp.Round(), run.Target().Theme(), res.Design); ok {
				res.Questions = []result.Question{q}
				v = step.Judge(run, p, replyFacts(run, &res, e.opts.AdoptCap, p))
			}
		}
		v = v.In(e.opts.Language)
		raw, err := encodeResult(&res)
		if err != nil {
			return nil, err
		}
		end, err := domain.NewJudgedEntry(stamp, run, v.Decision(), v.Closes(), raw)
		if err != nil {
			return nil, message.Errorf("実行の終わりを作れない: %w", "Cannot build the end of the run: %w", err)
		}
		return entryOf(end.WithNote(v.Why()).WithMovedTree(v.MovedTree())), nil
	case domain.UsageLimit, domain.ProviderDown:
		switch {
		case e.replaceable(run, issued):
			wake = stamp.At()
		case wake == 0:
			wake = stamp.At().Add(domain.DefaultLimits().Wait())
		}
		return entryOf(domain.NewDeferredEntry(stamp, run, out.Reason, wake)), nil
	case domain.ReplyRefused:
		// WHY: 読めない返事まで形の断りにすると、壊れた CLI を同じ席で起こし直し続けて人に上がる
		if e.replaceable(run, issued) && out.Reply != "" && !reply.ExtractReadable(out.Reply) {
			break
		}
		return entryOf(domain.NewReapedEntry(stamp, run, domain.ReplyRefused, false).WithNote(strings.Join(out.Refusal, "\n"))), nil
	case domain.PermissionDenied:
		return entryOf(domain.NewReapedEntry(stamp, run, domain.PermissionDenied, false).WithNote(strings.Join(out.Denied, "\n"))), nil
	}
	return entryOf(domain.NewReapedEntry(stamp, run, domain.NoReply, false).WithNote(strings.Join(out.Refusal, "\n"))), nil
}

// WHY: 独立レビューの席に限らないと、代わりの席も上限のとき、待たずに起こし直し続ける
func (e *Engine) replaceable(run domain.Run, issued domain.Entry) bool {
	return run.Step() == domain.StepReview && issued.Seat() == SeatIndependent && e.opts.Fallback != ""
}

// WHY: 代わりの席へ移る返答なしを試行に数えると、指摘で戻した後の1回の失敗で上限に着き、代わりの席が起きない
func (e *Engine) HandOver(end domain.Entry, seat string) domain.Entry {
	if end.Outcome() != domain.Reaped || end.Occupied() || !e.replaceable(end.Run(), end.WithSeat(end.Model(), seat)) {
		return end
	}
	if r := end.Reason(); r != domain.NoReply && r != domain.LeaseExpired && r != domain.PermissionDenied {
		return end
	}
	stamp := domain.NewStamp(end.At(), end.Round(), end.Lane(), end.Token())
	return domain.NewDeferredEntry(stamp, end.Run(), end.Reason(), end.At()).
		WithSeat(end.Model(), end.Seat()).WithUsage(end.Usage()).WithNote(end.Note())
}

// WHY: 通過判定と「もう一度」で試行と再スケジュールの数が0に戻るので、次の回は元の席から始まる
func (e *Engine) silent(lane domain.Lane) bool {
	if e.opts.Fallback == "" || lane.TriesAt(domain.StepReview)+lane.Rescheduled() == 0 {
		return false
	}
	switch lane.LastEnd() {
	case domain.NoReply, domain.LeaseExpired, domain.ProviderDown, domain.PermissionDenied:
		return lane.Seat() == SeatIndependent || lane.Seat() == SeatFallback
	case domain.ReplyRefused, domain.RunnerGone:
		return lane.Seat() == SeatFallback
	case domain.UsageLimit, domain.ReplyRecorded:
		return false
	}
	return false
}

func entryOf(e domain.Entry) *domain.Entry {
	return &e
}

// WHY: モデル名の無いトークンを書くと、次に読むときにこの行が読めない行として寄せられる
func (e *Engine) usageOf(out shape.Outcome, issued domain.Entry) domain.Usage {
	switch {
	case out.Usage.Missing() != "":
		return out.Usage
	case issued.Model() == "":
		return domain.NewMissingUsage(message.New("起こしたモデルの名が分からない", "The name of the launched model is unknown").In(e.opts.Language))
	}
	return out.Usage
}

// WHY: 無ければ nil（domain の値を作る関数の外で空の値を作らない）
func issuedOf(entries []domain.Entry, lane string, token int64) *domain.Entry {
	for i := len(entries) - 1; i >= 0; i-- {
		if entries[i].Kind() == domain.Issued && entries[i].Lane() == lane && entries[i].Token() == token {
			return &entries[i]
		}
	}
	return nil
}
