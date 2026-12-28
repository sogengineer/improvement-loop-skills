//declscope:namespace world

package application_test

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
	runnerdomain "github.com/sogengineer/improvement-loop-skills/internal/runner/domain"
)

var errWorldCrash = errors.New("ランナーが落ちた（試験の落とし込み）")

var worldLanes = []string{"a", "b"}

const worldLease = 10 * time.Minute

const worldSpan = domain.Span(worldLease / time.Millisecond)

type worldProc struct {
	lane     string
	token    int64
	started  string
	released bool
	answer   bool
	foreign  bool
	gen      int
}

type world struct {
	t               *rapid.T
	now             time.Time
	entries         []domain.Entry
	rec             domain.Record
	steps           map[string]int
	asked           map[string]bool
	procs           map[int]*worldProc
	exited          map[string]application.ChildEnd
	starts          int
	gen             int
	crashIn         int
	crashed         bool
	foreigns        int
	replaced        bool
	denies          bool
	unconfirmedStop bool
	recordFails     bool
	statusFails     bool
	guardsFail      bool
	step            domain.StepID
	records         int
}

type worldKid struct {
	w       *world
	pgid    int
	started string
	token   int64
}

func newWorld(t *rapid.T) *world {
	w := &world{t: t, now: time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC), rec: domain.NewRecord(), steps: map[string]int{},
		asked: map[string]bool{}, procs: map[int]*worldProc{}, exited: map[string]application.ChildEnd{}}
	for _, l := range worldLanes {
		w.steps[l] = w.intn(1, 2)
	}
	return w
}

func (w *world) call() error {
	if w.crashed {
		return errWorldCrash
	}
	if w.crashIn > 0 {
		w.crashIn--
		if w.crashIn == 0 {
			w.crashed = true
			return errWorldCrash
		}
	}
	return nil
}

func (w *world) Load() (domain.Record, error) {
	if err := w.call(); err != nil {
		return domain.NewRecord(), err
	}
	return w.rec, nil
}

func (w *world) Append(e domain.Entry) (domain.Record, error) {
	wroteThenCrash := w.crashIn == 1 && w.coin()
	if !wroteThenCrash {
		if err := w.call(); err != nil {
			return w.rec, err
		}
	}
	next, err := w.rec.Apply(e)
	if err != nil {
		return w.rec, err
	}
	w.checkStep(w.rec, next)
	w.entries = append(w.entries, e)
	w.rec = next
	if wroteThenCrash {
		return next, w.call()
	}
	return next, nil
}

func (w *world) Entries() ([]domain.Entry, error) {
	if err := w.call(); err != nil {
		return nil, err
	}
	return append([]domain.Entry(nil), w.entries...), nil
}

// WHY: 人の書き込みはランナーの落ちと関係の無い別のプロセスなので、落とし込みの数えに入れない
func (w *world) humanAppend(e domain.Entry) {
	if next, err := w.rec.Apply(e); err == nil {
		w.checkStep(w.rec, next)
		w.entries = append(w.entries, e)
		w.rec = next
	}
}

func (w *world) InstallGuards(context.Context) error {
	if err := w.call(); err != nil {
		return err
	}
	if w.guardsFail {
		return errors.New("install-guards が終了コード 1 で終わった: 設定のファイルに書けない（試験の断り）")
	}
	return nil
}

func (w *world) StartHeld(spec application.LaunchSpec) (application.Child, error) {
	if err := w.call(); err != nil {
		return nil, err
	}
	for pgid := 1; pgid <= 3; pgid++ {
		if _, used := w.procs[pgid]; !used {
			w.starts++
			started := fmt.Sprintf("s%d", w.starts)
			w.procs[pgid] = &worldProc{lane: spec.Lane, token: spec.Token, started: started, answer: spec.Answer, gen: w.gen}
			return &worldKid{w: w, pgid: pgid, started: started, token: spec.Token}, nil
		}
	}
	return nil, errors.New("組の番号が尽きた")
}

func (w *world) StopGroup(g domain.Group) (bool, error) {
	if err := w.call(); err != nil {
		return false, err
	}
	if w.unconfirmedStop {
		return false, errors.New("子の組の頭の始まりの時刻を読めないのに、組が残っている（試験）")
	}
	if p, has := w.procs[g.Pgid()]; has && p.started == g.StartedAt() {
		delete(w.procs, g.Pgid())
		return true, nil
	}
	return false, nil
}

func (w *world) Occupants(dirs []string) ([]string, error) {
	if err := w.call(); err != nil {
		return nil, err
	}
	var found []string
	for pgid, p := range w.procs {
		for _, d := range dirs {
			if !p.foreign && d == "/wt/"+p.lane {
				found = append(found, fmt.Sprint(pgid))
			}
		}
	}
	return found, nil
}

func (w *world) Now() domain.Instant { return domain.Instant(w.now.UnixMilli()) }

func (w *world) Sleep(context.Context, domain.Span) error { return nil }

func (w *world) Line(string) {}

func (w *world) Replaced() bool { return w.replaced }

func (w *world) Try(context.Context, runnerdomain.PreflightOperation) error {
	if err := w.call(); err != nil {
		return err
	}
	if w.denies {
		return errors.New("権限で断られた（試験の断り）")
	}
	return nil
}

func (k *worldKid) Token() int64 { return k.token }

func (k *worldKid) Group() domain.Group { return domain.NewGroup(k.pgid, k.started) }

func (k *worldKid) Release() error {
	if err := k.w.call(); err != nil {
		return err
	}
	if p, has := k.w.procs[k.pgid]; has && p.started == k.started {
		p.released = true
	}
	return nil
}

func (k *worldKid) Ended() (application.ChildEnd, bool) {
	if end, has := k.w.exited[k.started]; has {
		return end, true
	}
	p, has := k.w.procs[k.pgid]
	return application.ChildEnd{}, !has || p.started != k.started
}

func (w *world) ports() application.RunnerPorts {
	return application.RunnerPorts{Record: w, Engine: worldEngine{w: w}, Processes: w, Occupancy: w, Clock: w, Log: w, Binary: w, Preflight: w}
}

func (w *world) checkStep(before, after domain.Record) {
	for _, name := range after.Names() {
		a, b := before.Lane(name), after.Lane(name)
		switch {
		case b.Token() < a.Token() || b.Done() < a.Done():
			w.t.Fatalf("番号か進みが減った: %s", name)
		case a.State() == domain.Closed && fmt.Sprint(b) != fmt.Sprint(a):
			w.t.Fatalf("閉じたレーンが変わった: %s", name)
		case (b.Done() != a.Done() || b.Rescheduled() > a.Rescheduled() || (b.State() == domain.AwaitingAnswer && a.State() != domain.AwaitingAnswer)) &&
			(!a.Open() || b.Open()):
			w.t.Fatalf("開いている番号の外から返答が入った: %s", name)
		case b.Token() != a.Token() && (b.Token() != a.Token()+1 || !b.Open() || a.Open()):
			w.t.Fatalf("番号が1つずつ増えていない: %s %d→%d", name, a.Token(), b.Token())
		case a.Answer() && !b.Answer() && b.Done() <= a.Done():
			w.t.Fatalf("答えがステップの進みの前に消えた: %s", name)
		case !a.Answer() && b.Answer() && b.State() != domain.Pending:
			w.t.Fatalf("答えが入った先が待ちでない: %s", name)
		case a.State() == domain.AwaitingAnswer && b.State() != domain.AwaitingAnswer && b.State() != domain.Closed && (b.State() != domain.Pending || !b.Answer()):
			w.t.Fatalf("答え待ちから答えの無いまま出た: %s", name)
		}
	}
}

func (w *world) checkState() {
	refolded, bad := domain.FoldRecord(w.entries)
	if len(bad) > 0 || fmt.Sprint(refolded) != fmt.Sprint(w.rec) {
		w.t.Fatalf("読み直した記録が同じ状態にならない")
	}
	writers := map[string]int{}
	foreigns := 0
	for pgid, p := range w.procs {
		if p.foreign {
			foreigns++
			continue
		}
		writers[p.lane]++
		l := w.rec.Lane(p.lane)
		if p.token > l.Token() {
			w.t.Fatalf("記録より新しい番号の子がいる: %s", p.lane)
		}
		if p.released && (!l.Open() || l.Token() != p.token || l.Group() != domain.NewGroup(pgid, p.started)) {
			w.t.Fatalf("記録に無い子・閉じた番号の子が動いている: %s 番号 %d", p.lane, p.token)
		}
		if l.Open() && l.Token() == p.token && p.answer != l.Answer() {
			w.t.Fatalf("依頼文に記録の答えが入っていない: %s", p.lane)
		}
	}
	for lane, n := range writers {
		if n > 1 {
			w.t.Fatalf("1つの worktree に書く組が %d ある: %s", n, lane)
		}
	}
	if foreigns < w.foreigns {
		w.t.Fatalf("番号を使い回した関係の無いプロセスを止めた")
	}
	w.foreigns = foreigns
	for _, name := range w.rec.Names() {
		l := w.rec.Lane(name)
		if l.Open() != (l.State() == domain.Running) || (l.Group().Pgid() != 0 && !l.Open()) {
			w.t.Fatalf("記録を畳んだ状態が食い違う: %s %s", name, l.State())
		}
	}
}

func (w *world) round(r *application.Runner) (*application.Runner, bool) {
	stop, err := r.Round(context.Background())
	if w.crashed || errors.Is(err, errWorldCrash) {
		return w.restart(), false
	}
	if err != nil {
		w.t.Fatalf("回りが誤りを返した: %v", err)
	}
	if stop == application.RunnerDrained {
		w.drained()
		return w.restart(), false
	}
	return r, stop != application.RunnerKeepGoing
}

func (w *world) drained() {
	for _, name := range w.rec.Names() {
		if w.rec.Lane(name).Open() {
			w.t.Fatalf("開いている番号があるのにドレインで終わった: %s", name)
		}
	}
	w.replaced = false
}

func (w *world) restart() *application.Runner {
	w.crashed, w.crashIn = false, 0
	for pgid, p := range w.procs {
		if !p.foreign && !p.released && p.gen == w.gen && w.coin() {
			delete(w.procs, pgid)
		}
	}
	w.gen++
	r := application.NewRunner(w.ports(), worldLimits())
	if err := r.Start(context.Background(), false); err != nil {
		if !w.crashed && !errors.Is(err, errWorldCrash) {
			w.t.Fatalf("起きる手順が誤りを返した: %v", err)
		}
		return w.restart()
	}
	return r
}

// WHY: 短い試験でも起こし直しの密度に当たるように、窓を長く、回数を小さくする
func worldLimits() domain.Limits {
	return domain.NewLimits(2, 4, 1, worldSpan, worldSpan).
		WithTotals(3*worldSpan, 6*worldSpan, 0).
		WithDensity(domain.NewDensity(100*worldSpan, 3), domain.NewDensity(100*worldSpan, 2))
}

func (w *world) pick(match func(*worldProc) bool) (int, *worldProc, bool) {
	var found []int
	for pgid := 1; pgid <= 3; pgid++ {
		if p, has := w.procs[pgid]; has && match(p) {
			found = append(found, pgid)
		}
	}
	if len(found) == 0 {
		return 0, nil, false
	}
	pgid := worldPick(w, found)
	return pgid, w.procs[pgid], true
}

// WHY: 子が結果のファイルを書いて終わる・書かずに終わる。結果の有無は記録の外の事実なので、終わった子の控えに置く
func (w *world) kidEnds(reply bool) {
	pgid, p, ok := w.pick(func(p *worldProc) bool { return !p.foreign && p.released })
	if !ok {
		return
	}
	w.exited[p.started] = application.ChildEnd{ReplyWritten: reply}
	delete(w.procs, pgid)
}

func (w *world) human() {
	lane := worldPick(w, worldLanes)
	switch w.intn(0, 4) {
	case 0:
		w.asked[lane] = false
		w.humanAppend(domain.NewAnsweredEntry(worldLane(w, lane), "{}"))
	case 1:
		w.humanAppend(domain.NewInstructionEntry(worldLane(w, lane), domain.Retry))
	case 2:
		w.humanAppend(domain.NewInstructionEntry(worldLane(w, lane), domain.Abandon))
	case 3:
		w.humanAppend(domain.NewInstructionEntry(worldLoop(w), domain.Halt))
	default:
		w.humanAppend(domain.NewBootedEntry(worldNow(w), true))
	}
}

func (w *world) environment() {
	switch w.intn(0, 11) {
	case 0:
		w.kidEnds(true)
	case 1:
		w.kidEnds(false)
	case 2:
		if pgid, _, ok := w.pick(func(p *worldProc) bool { return !p.foreign }); ok {
			delete(w.procs, pgid)
		}
	case 3:
		if pgid, _, ok := w.pick(func(p *worldProc) bool { return !p.foreign && !p.released && p.gen < w.gen }); ok {
			delete(w.procs, pgid)
		}
	case 4:
		w.stranger()
	case 5:
		w.now = w.now.Add(worldLease / 2)
	case 6:
		w.intruder()
	case 7:
		w.replaced = true
	case 8:
		w.denies = !w.denies
	case 9:
		w.recordFails = !w.recordFails
	case 10:
		w.statusFails = !w.statusFails
	default:
		w.crashIn = w.intn(1, 12)
	}
}

func (w *world) intruder() {
	lane := worldPick(w, worldLanes)
	for _, p := range w.procs {
		if !p.foreign && p.lane == lane {
			return
		}
	}
	for pgid := 1; pgid <= 3; pgid++ {
		if _, used := w.procs[pgid]; !used {
			w.starts++
			w.procs[pgid] = &worldProc{lane: lane, started: fmt.Sprintf("s%d", w.starts), gen: -1}
			return
		}
	}
}

func (w *world) stranger() {
	for _, name := range w.rec.Names() {
		g := w.rec.Lane(name).Group()
		if _, used := w.procs[g.Pgid()]; g.Pgid() != 0 && !used {
			w.starts++
			w.procs[g.Pgid()] = &worldProc{started: fmt.Sprintf("s%d", w.starts), foreign: true}
			return
		}
	}
}

func (w *world) settles(r *application.Runner) {
	kids := worldPick(w, []string{"cooperative", "silent", "hang"})
	for i := 0; i < 200; i++ {
		var done bool
		if r, done = w.round(r); done {
			break
		}
		w.checkState()
		for pgid, p := range w.procs {
			hang := p.released && kids == "hang"
			if !p.foreign && !hang && (p.released || p.gen < w.gen) {
				w.exited[p.started] = application.ChildEnd{ReplyWritten: kids == "cooperative" && w.coin()}
				delete(w.procs, pgid)
			}
		}
		w.now = w.now.Add(worldLease)
	}
	for _, name := range worldLanes {
		l := w.rec.Lane(name)
		if w.rec.Halted() && !w.rec.BootStall() && l.Open() {
			w.t.Fatalf("ループを止めた後に、開いている番号が残った: %s", name)
		}
		if !w.rec.Halted() && w.rec.Stall() == "" && !l.Settled() && (!w.asked[name] || l.State() != domain.Pending) {
			w.t.Fatalf("人が何もしないのに、レーンが着かない: %s %s", name, l.State())
		}
	}
}

// WHY: 合図を記録の前に送る壊し方は、数百本に1本でしか見えない。rapid の既定の 100 本に戻すと見逃す
const worldChecks = "1500"

func TestMain(m *testing.M) {
	flag.Parse()
	given := false
	flag.Visit(func(f *flag.Flag) { given = given || f.Name == "rapid.checks" })
	if !given {
		if err := flag.Set("rapid.checks", worldChecks); err != nil {
			panic(err)
		}
	}
	m.Run()
}

func (w *world) intn(lo, hi int) int {
	return rapid.IntRange(lo, hi).Draw(w.t, "n")
}

func (w *world) coin() bool {
	return rapid.Bool().Draw(w.t, "coin")
}

func worldPick[T any](w *world, from []T) T {
	return rapid.SampledFrom(from).Draw(w.t, "pick")
}

func TestRestartsInAWindowStallTheLoopUntilResume(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := newWorld(t)
		var r *application.Runner
		for i := 0; i < 4; i++ {
			r = w.restart()
		}
		if !w.rec.BootStall() {
			t.Fatalf("4回の起動でループ全体のエスカレーションが出ない: %q %q", w.rec.Stall(), w.rec.StallReason())
		}
		before := len(w.entries)
		for i := 0; i < 3; i++ {
			r, _ = w.round(r)
		}
		if len(w.entries) != before {
			t.Fatalf("起こし直しが続いた後に、再開の前に記録へ書いた: %v", w.entries[before:])
		}
		w.humanAppend(domain.NewBootedEntry(worldNow(w), true))
		for i := 0; i < 3; i++ {
			r, _ = w.round(r)
		}
		if w.rec.Stall() != "" || len(w.rec.Names()) == 0 {
			t.Fatalf("再開の後に進まない: %q %v", w.rec.Stall(), w.rec.Names())
		}
	})
}

func TestPreflightDenialStartsNothingUntilResume(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := newWorld(t)
		w.denies = true
		r := w.restart()
		for i := 0; i < w.intn(1, 6); i++ {
			r, _ = w.round(r)
		}
		if w.rec.Stall() != domain.PreflightDenied || w.rec.StallNote() == "" {
			t.Fatalf("事前点検で断られたのに、1枚の文つきのループ全体のエスカレーションが無い: %q %q", w.rec.Stall(), w.rec.StallNote())
		}
		if w.starts != 0 {
			t.Fatalf("事前点検で断られたのに、子を %d 回起こした", w.starts)
		}
		loopWide := 0
		for _, e := range w.entries {
			if e.Kind() == domain.EscalatedKind && e.Lane() == "" {
				loopWide++
			}
		}
		if loopWide != 1 {
			t.Fatalf("ループ全体のエスカレーションが %d 枚（1枚のはず）", loopWide)
		}
		w.denies = false
		w.humanAppend(domain.NewBootedEntry(worldNow(w), true))
		for i := 0; i < 4 && w.starts == 0; i++ {
			r, _ = w.round(r)
		}
		if w.rec.Stall() != "" || w.starts == 0 {
			t.Fatalf("断りが直って再開した後に起こし始めない: %q 起こした数 %d", w.rec.Stall(), w.starts)
		}
	})
}

func worldNow(w *world) domain.Instant {
	return domain.Instant(w.now.UnixMilli())
}

func worldLoop(w *world) domain.Stamp {
	return domain.NewStamp(worldNow(w), 0, "", 0)
}

func worldLane(w *world, lane string) domain.Stamp {
	return domain.NewStamp(worldNow(w), 1, lane, 0)
}

func worldEndOf(w *world, lane string, token int64) (domain.Entry, bool) {
	for _, e := range w.entries {
		if e.Kind() == domain.RunEnded && e.Lane() == lane && e.Token() == token {
			return e, true
		}
	}
	return domain.Entry{}, false
}

func worldIssueA(w *world, r *application.Runner) *application.Runner {
	r, _ = w.round(r)
	if !w.rec.Lane("a").Open() {
		w.t.Fatalf("起きていない: %s", w.rec.Lane("a").State())
	}
	return r
}

func TestResumeClearsTheEscalationWindow(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := newWorld(t)
		r := w.restart()
		for _, l := range []string{"x", "y", "z"} {
			w.humanAppend(domain.NewEscalatedEntry(worldLane(w, l), domain.LimitReached, domain.NoReply, 0))
		}
		r, _ = w.round(r)
		if w.rec.Stall() != domain.RestartBurst || w.rec.StallReason() != domain.NoReply {
			t.Fatalf("前提: 同じ終了理由が3つで束ねない: %q %q", w.rec.Stall(), w.rec.StallReason())
		}
		for _, l := range []string{"x", "y", "z"} {
			w.humanAppend(domain.NewInstructionEntry(worldLane(w, l), domain.Retry))
		}
		w.humanAppend(domain.NewBootedEntry(worldNow(w), true))
		w.now = w.now.Add(time.Minute)
		w.round(r)
		if w.rec.Stall() != "" {
			t.Fatalf("再開した次の回りで、また止まった: %q", w.rec.Stall())
		}
	})
}

func TestEngineSilenceIsTold(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := newWorld(t)
		r := w.restart()
		r, _ = w.round(r)
		w.statusFails = true
		for i := 0; i < 3; i++ {
			r, _ = w.round(r)
			w.now = w.now.Add(worldLease / 2)
		}
		if w.rec.Stall() != domain.RunTimeLimit || !strings.Contains(w.rec.StallNote(), "券を作れない") {
			t.Fatalf("エンジンが券を作れないのが続いても知らせない: %q %q", w.rec.Stall(), w.rec.StallNote())
		}
		w.statusFails = false
		w.humanAppend(domain.NewBootedEntry(worldNow(w), true))
		w.round(r)
		if w.rec.Stall() != "" {
			t.Fatalf("作れるようになって再開したのに、また止まった: %q", w.rec.Stall())
		}
	})
}

func TestGuardFailureIsCountedAndTold(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := newWorld(t)
		w.guardsFail = true
		r := w.restart()
		w.round(r)
		booted := 0
		for _, e := range w.entries {
			if e.Kind() == domain.Booted {
				booted++
			}
		}
		if booted != 1 || w.rec.Stall() != domain.PreflightDenied || !strings.Contains(w.rec.StallNote(), "設定のファイルに書けない") || w.starts != 0 {
			t.Fatalf("ガードを入れられないのに、数えない・知らせない・起こした: 起動 %d %q %q 起こした %d", booted, w.rec.Stall(), w.rec.StallNote(), w.starts)
		}
	})
}

func TestIssueUsesTheStepLease(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := newWorld(t)
		w.step = worldPick(w, []domain.StepID{domain.StepImplement, domain.StepAccept, domain.StepDesign})
		limits := worldLimits().WithStep(domain.StepImplement, 2, 4*worldSpan).WithStep(domain.StepAccept, 2, 2*worldSpan)
		r := application.NewRunner(w.ports(), limits)
		if err := r.Start(context.Background(), false); err != nil {
			t.Fatal(err)
		}
		r = worldIssueA(w, r)
		l := w.rec.Lane("a")
		lease := limits.StepLease(w.step)
		if l.LeaseUntil() != worldNow(w).Add(lease) {
			t.Fatalf("%s のリースで起こしていない: %d（期待 %d）", w.step, l.LeaseUntil()-worldNow(w), lease)
		}
		group := l.Group()
		w.now = w.now.Add(time.Duration(lease-1) * time.Millisecond)
		r, _ = w.round(r)
		if !w.rec.Lane("a").Open() {
			t.Fatalf("%s のリースの前に閉じた", w.step)
		}
		w.now = w.now.Add(time.Millisecond)
		w.round(r)
		if end, ok := worldEndOf(w, "a", 1); !ok || end.Reason() != domain.LeaseExpired {
			t.Fatalf("%s のリースを過ぎても閉じない: 終わり %v 理由 %q", w.step, ok, end.Reason())
		}
		if p, alive := w.procs[group.Pgid()]; alive && p.started == group.StartedAt() {
			t.Fatalf("%s のリースを過ぎても、子の組が動き続けている", w.step)
		}
	})
}

func TestAReplyAfterTheLeaseReachesTheRecordWithoutAHuman(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := newWorld(t)
		r := worldIssueA(w, w.restart())
		lease := w.rec.Lane("a").LeaseUntil()
		w.now = time.UnixMilli(int64(lease)).UTC().Add(time.Duration(w.intn(0, 3)) * worldLease)
		for pgid, p := range w.procs {
			if p.lane == "a" {
				w.exited[p.started] = application.ChildEnd{ReplyWritten: true, Usage: domain.NewUsage(1, 1, 1)}
				delete(w.procs, pgid)
			}
		}
		records := w.records
		w.round(r)
		end, ok := worldEndOf(w, "a", 1)
		if !ok || end.Reason() == domain.LeaseExpired || w.records != records+1 {
			t.Fatalf("時間切れの後に書いた返答をエンジンに読ませず閉じた: 終わり %v 理由 %q 読ませた %d 回", ok, end.Reason(), w.records-records)
		}
	})
}

func TestAnUnreadableResultClosesTheNumberWithoutAReply(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := newWorld(t)
		r := worldIssueA(w, w.restart())
		w.recordFails = true
		for pgid, p := range w.procs {
			if p.lane == "a" {
				w.exited[p.started] = application.ChildEnd{ReplyWritten: w.coin()}
				delete(w.procs, pgid)
			}
		}
		w.round(r)
		end, ok := worldEndOf(w, "a", 1)
		if !ok || end.Reason() != domain.NoReply || end.Usage().Missing() == "" {
			t.Fatalf("結果を読めないのに、返答の無い終わりで閉じない: 終わり %v 理由 %q", ok, end.Reason())
		}
	})
}
