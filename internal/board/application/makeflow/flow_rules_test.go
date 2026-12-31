//declscope:core

package makeflow

import (
	"errors"
	"slices"
	"strconv"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/videomake"
)

const (
	askedTitle = "一覧の読みが速くなりました"
	madeSha    = "abc"
)

type crash struct{}

type fakeJob struct {
	sha    string
	report *videomake.Report
}

// WHY: 落ちる位置は口を呼ぶたびに数える。書き込みの前後のどちらでも落とせる
type fakeStore struct {
	state     videomake.State
	jobs      map[string]*fakeJob
	children  map[string]bool
	working   string
	attaching bool
	gated     bool
	fuse      int
	opened    int
	doubled   bool
	startFail error
}

func newFake() (*Flow, *fakeStore) {
	s := &fakeStore{state: videomake.NewState(nil, nil, nil), jobs: map[string]*fakeJob{}, children: map[string]bool{}}
	return &Flow{Store: s, Start: s.start, Halt: s.halt}, s
}

func (s *fakeStore) step() {
	if s.fuse > 0 {
		s.fuse--
		if s.fuse == 0 {
			panic(crash{})
		}
	}
}

func (s *fakeStore) start(id string) error {
	s.step()
	if s.startFail != nil {
		return s.startFail
	}
	s.doubled = s.doubled || s.working != ""
	for other, alive := range s.children {
		s.doubled = s.doubled || alive && other != id
	}
	s.working, s.children[id] = id, true
	return nil
}

func (s *fakeStore) halt(id string) error {
	s.step()
	delete(s.children, id)
	if s.working == id {
		s.working = ""
	}
	return nil
}

func (s *fakeStore) Gate() (func(), error) {
	s.step()
	if s.gated {
		return nil, errors.New("gate を二重に取った")
	}
	s.gated = true
	return func() { s.gated = false }, nil
}

func (s *fakeStore) Load() (videomake.State, error) {
	s.step()
	return s.state, nil
}

func (s *fakeStore) Save(state videomake.State) error {
	s.step()
	s.state = state
	return nil
}

func (s *fakeStore) Open(id string, _ videomake.Order) (string, error) {
	s.step()
	s.opened++
	s.jobs[id] = &fakeJob{sha: "sha" + strconv.Itoa(s.opened)}
	return s.jobs[id].sha, nil
}

func sortedKeys[V any](from map[string]V) []string {
	keys := make([]string, 0, len(from))
	for key := range from {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func (s *fakeStore) Jobs() ([]string, error) {
	s.step()
	return sortedKeys(s.jobs), nil
}

func (s *fakeStore) Remove(id string) error {
	s.step()
	delete(s.jobs, id)
	return nil
}

func (s *fakeStore) Dir(id string) string { return "/jobs/" + id }

func (s *fakeStore) Working() bool { s.step(); return s.working != "" }

func (s *fakeStore) Attaching() bool { s.step(); return s.attaching }

func (s *fakeStore) HoldAttach() (func(), bool) {
	s.step()
	if s.attaching {
		return nil, false
	}
	s.attaching = true
	return func() { s.attaching = false }, true
}

func (s *fakeStore) Report(id string) *videomake.Report {
	s.step()
	if job := s.jobs[id]; job != nil {
		return job.report
	}
	return nil
}

func (s *fakeStore) Forget(id string) error {
	s.step()
	if job := s.jobs[id]; job != nil {
		job.report = nil
	}
	return nil
}

func (s *fakeStore) Video(id, path string) (string, videomake.File, bool) {
	s.step()
	if s.jobs[id] == nil {
		return "", videomake.NewFile(0, ""), false
	}
	return "/jobs/" + id + "/film/" + path, videomake.NewFile(1, madeSha), true
}

func (s *fakeStore) madeID() string {
	made, _ := s.state.Made()
	return made.ID()
}

func (s *fakeStore) nextID() string {
	next, _ := s.state.Next()
	return next.ID()
}

// WHY: 作る側が子を止めてから照らすので、release で作業のロックと子が一緒に消える
func (s *fakeStore) release() {
	delete(s.children, s.working)
	s.working = ""
}

const (
	goodReport      = "good"
	wrongTitle      = "題が違う"
	wrongVoice      = "声が違う"
	missingDecision = "決めたことが抜けた"
	failedReport    = "失敗"
	noReport        = "結果が無い"
)

func (s *fakeStore) write(id, kind string) {
	job := s.jobs[id]
	if job == nil || kind == noReport {
		return
	}
	title, voice, decided, outcome := askedTitle, "声A", []string{"length"}, "made"
	switch kind {
	case wrongTitle:
		title = "エージェントが変えた題です"
	case wrongVoice:
		voice = "声B"
	case missingDecision:
		decided = nil
	case failedReport:
		outcome = "failed"
	}
	reason := videomake.NewFailure(videomake.KindInternal, "", "m", true)
	used := videomake.NewOrder(nil, title, "3", voice, 1, nil)
	claim := videomake.NewJob(id, videomake.NewTarget("", "", 0), used).Sealed(job.sha).Filmed("out/a.mp4", madeSha, nil).Failed(&reason)
	report := videomake.NewReport(outcome, claim, decided)
	job.report = &report
}

func order() videomake.Order {
	return videomake.NewOrder([]byte("{}"), askedTitle, "3", "声A", 1, nil)
}

func target(number int) videomake.Target { return videomake.NewTarget("loop", "o/r", number) }

func crashes(do func()) (died bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(crash); !ok {
				panic(r)
			}
			died = true
		}
	}()
	do()
	return false
}

type run struct {
	t    *rapid.T
	flow *Flow
	fake *fakeStore
	good map[string]bool
	// WHY: 前の動画が無くなってよい操作だったかを、この回の操作ごとに立てる
	mayLose bool
}

func (r *run) check(err error) {
	if err != nil {
		r.t.Fatal(err)
	}
}

func (r *run) someID() string {
	return rapid.SampledFrom([]string{r.fake.nextID(), r.fake.madeID(), "old"}).Draw(r.t, "id")
}

func (r *run) ask() {
	_, err := r.flow.Ask(target(rapid.IntRange(1, 2).Draw(r.t, "pr")), order())
	r.check(err)
}

func (r *run) remake() {
	_, err := r.flow.Remake(r.someID(), order())
	r.check(err)
}

func (r *run) resume() {
	_, err := r.flow.Continue(r.someID())
	r.check(err)
}

func (r *run) stop() {
	_, err := r.flow.Stop(r.someID())
	r.check(err)
}

func (r *run) drop() {
	id := r.someID()
	r.mayLose = id != "" && id == r.fake.state.Current()
	_, err := r.flow.Drop(id)
	r.check(err)
}

func (r *run) finish() {
	id := r.fake.working
	if id == "" {
		return
	}
	kind := rapid.SampledFrom([]string{goodReport, wrongTitle, wrongVoice, missingDecision, failedReport, noReport}).Draw(r.t, "report")
	r.fake.write(id, kind)
	r.good[id] = r.good[id] || kind == goodReport
	r.mayLose = r.good[id]
	r.check(r.flow.Settle(id, nil, r.fake.release))
}

func (r *run) die() { r.fake.working = "" }

func (r *run) attach() {
	made := r.fake.madeID()
	_, done, refused, err := r.flow.Attach(made)
	r.check(err)
	if done == nil {
		return
	}
	if refused != videomake.Accepted {
		r.t.Fatal("断ったのに done を返した")
	}
	dropped, err := r.flow.Drop(made)
	r.check(err)
	remade, err := r.flow.Remake(made, order())
	r.check(err)
	if dropped != videomake.RefusedAttaching || remade != videomake.RefusedAttaching {
		r.t.Fatalf("付けている間に消す・作り直すを通した: %s %s", dropped, remade)
	}
	switch rapid.SampledFrom([]string{"付いた", "分からない", "落ちた"}).Draw(r.t, "attach") {
	case "付いた":
		r.mayLose = true
		r.check(done(true))
	case "分からない":
		r.check(done(false))
		if r.fake.madeID() != made || r.fake.jobs[made] == nil {
			r.t.Fatal("付いたか分からないのに消した")
		}
	default:
		r.fake.attaching = false
	}
}

func (r *run) step() {
	ops := map[string]func(){"ask": r.ask, "remake": r.remake, "continue": r.resume, "stop": r.stop, "drop": r.drop, "finish": r.finish, "die": r.die, "attach": r.attach}
	op := rapid.SampledFrom(sortedKeys(ops)).Draw(r.t, "op")
	before := r.fake.madeID()
	r.mayLose = false
	r.fake.fuse = 0
	if rapid.Bool().Draw(r.t, "crash") {
		r.fake.fuse = rapid.IntRange(1, 14).Draw(r.t, "at")
	}
	if crashes(ops[op]) {
		// WHY: 落ちたプロセスのロックは OS が外す
		r.fake.gated, r.fake.attaching = false, false
		if op == "finish" {
			r.fake.working = ""
		}
	}
	r.fake.fuse = 0
	r.invariants(op, before)
}

func (r *run) invariants(op, before string) {
	made, hasMade := r.fake.state.Made()
	next, hasNext := r.fake.state.Next()
	if hasMade && hasNext && made.Target().Number() != next.Target().Number() {
		r.t.Fatal("2つの PR の動画を持った")
	}
	if r.fake.doubled {
		r.t.Fatal("前の作業や子が残るのに次を起こした")
	}
	after := made.ID()
	if before != "" && after != before && !r.mayLose {
		r.t.Fatalf("%s で前の動画が無くなった", op)
	}
	if after != "" && (!r.good[after] || r.fake.jobs[after] == nil) {
		r.t.Fatalf("照らしに通らない物か、フォルダの無い物が「できた」: %s", after)
	}
	_, _, err := r.flow.Look()
	r.check(err)
	if r.fake.working != "" || r.fake.attaching {
		return
	}
	for id := range r.fake.jobs {
		if !r.fake.state.Holds(id) {
			r.t.Fatalf("%s の後に、指されない作った物が残った", op)
		}
	}
	for id := range r.fake.children {
		if r.fake.jobs[id] == nil {
			r.t.Fatalf("%s の後に、消した動画の子が残った", op)
		}
	}
}

func TestAnyOrderOfOperationsAndCrashesKeepsTheFiveProperties(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		flow, fake := newFake()
		r := &run{t: t, flow: flow, fake: fake, good: map[string]bool{}}
		// WHY: 空から始めるだけだと、できた動画がある時の操作にめったに届かない
		if rapid.Bool().Draw(t, "made") {
			_, err := flow.Ask(target(1), order())
			r.check(err)
			id := fake.working
			fake.write(id, goodReport)
			r.good[id] = true
			r.check(flow.Settle(id, nil, fake.release))
		}
		for left := rapid.IntRange(1, 60).Draw(t, "steps"); left > 0; left-- {
			r.step()
		}
	})
}

func made(t *testing.T) (*Flow, *fakeStore, string) {
	t.Helper()
	flow, fake := newFake()
	if refused, err := flow.Ask(target(1), order()); err != nil || refused != videomake.Accepted {
		t.Fatal(refused, err)
	}
	id := fake.working
	fake.write(id, goodReport)
	if err := flow.Settle(id, nil, fake.release); err != nil || fake.madeID() != id {
		t.Fatal("作れない", err)
	}
	return flow, fake, id
}

func TestRemakingWhileWorkingStartsOverUnderANewNumber(t *testing.T) {
	flow, fake := newFake()
	if _, err := flow.Ask(target(1), order()); err != nil {
		t.Fatal(err)
	}
	first := fake.working
	if refused, err := flow.Ask(target(1), order()); err != nil || refused != videomake.RefusedBusy {
		t.Fatalf("作っている間の頼みを通した: %s %v", refused, err)
	}
	if refused, err := flow.Remake(first, order()); err != nil || refused != videomake.Accepted {
		t.Fatal(refused, err)
	}
	if fake.working == first || fake.jobs[first] != nil || fake.children[first] || len(fake.jobs) != 1 {
		t.Fatalf("前の作りかけが残った: %v %v", fake.jobs, fake.children)
	}
	if refused, err := flow.Remake(first, order()); err != nil || refused != videomake.RefusedStale {
		t.Fatalf("古い番号が効いた: %s %v", refused, err)
	}
}

func TestGivingUpARemakeKeepsThePreviousVideo(t *testing.T) {
	flow, fake, first := made(t)
	if _, err := flow.Remake(first, order()); err != nil {
		t.Fatal(err)
	}
	second := fake.working
	if _, _, refused, err := flow.Attach(first); err != nil || refused != videomake.RefusedBusy {
		t.Fatalf("作り直している間に付けた: %s %v", refused, err)
	}
	fake.working = ""
	if _, status, err := flow.Look(); err != nil || status != videomake.StatusRemakeStopped {
		t.Fatal(status, err)
	}
	if path, found, err := flow.Video(first); err != nil || !found || path == "" {
		t.Fatal("止まった間に前の動画が読めない", err)
	}
	if refused, err := flow.Stop(second); err != nil || refused != videomake.Accepted {
		t.Fatal(refused, err)
	}
	if fake.madeID() != first || fake.jobs[first] == nil || fake.jobs[second] != nil || fake.children[second] {
		t.Fatal("作りかけだけを消していない")
	}
	held, done, refused, err := flow.Attach(first)
	if err != nil || refused != videomake.Accepted || held.Dir != "/jobs/"+first || held.Video == "" {
		t.Fatal(held, refused, err)
	}
	if err := done(false); err != nil || fake.madeID() != first || fake.jobs[first] == nil || fake.attaching {
		t.Fatal("付いたと確かめられないのに消した", err)
	}
	_, done, refused, err = flow.Attach(first)
	if err != nil || refused != videomake.Accepted {
		t.Fatal(refused, err)
	}
	if err := done(true); err != nil || fake.madeID() != "" || len(fake.jobs) != 0 || fake.attaching {
		t.Fatal("付いた後に残った", err)
	}
	if last, has := fake.state.Last(); !has || last.Target().Number() != 1 {
		t.Fatal("付いた後に直前の注文が消えた")
	}
}

func TestDroppingThatDiesPartwayIsFinishedByTheNextLook(t *testing.T) {
	for at := 1; at < 16; at++ {
		flow, fake, first := made(t)
		if _, err := flow.Remake(first, order()); err != nil {
			t.Fatal(err)
		}
		second := fake.working
		fake.fuse = at
		crashes(func() {
			if _, err := flow.Drop(second); err != nil {
				t.Fatal(err)
			}
		})
		fake.fuse, fake.gated = 0, false
		if _, _, err := flow.Look(); err != nil {
			t.Fatal(err)
		}
		if fake.state.Current() == "" && (len(fake.jobs) != 0 || len(fake.children) != 0) {
			t.Fatalf("%d で落ちた後に残った: %v %v", at, fake.jobs, fake.children)
		}
	}
}

func TestContinuingForgetsOnlyAReportThatDidNotPass(t *testing.T) {
	flow, fake := newFake()
	if _, err := flow.Ask(target(1), order()); err != nil {
		t.Fatal(err)
	}
	id := fake.working
	if err := flow.Head(id, "head1"); err != nil {
		t.Fatal(err)
	}
	fake.write(id, goodReport)
	fake.working = ""
	if passed, err := flow.Passes(id); err != nil || !passed {
		t.Fatal("通る結果を断った", err)
	}
	if refused, err := flow.Continue(id); err != nil || refused != videomake.Accepted || fake.jobs[id].report == nil {
		t.Fatal("通る結果を消した", refused, err)
	}
	fake.write(id, wrongTitle)
	cause := videomake.NewFailure(videomake.KindQuota, "", "使用量の上限", true)
	if err := flow.Settle(id, &cause, fake.release); err != nil {
		t.Fatal(err)
	}
	if next, _ := fake.state.Next(); next.Failure() == nil || *next.Failure() != cause || next.Head() != "head1" {
		t.Fatalf("止まった理由が違う: %+v", next)
	}
	if refused, err := flow.Continue(id); err != nil || refused != videomake.Accepted || fake.jobs[id].report != nil || fake.working != id {
		t.Fatal("通らない結果を残して続けた", refused, err)
	}
}

func TestAWorkThatCannotStartIsShownAsStopped(t *testing.T) {
	flow, fake := newFake()
	fake.startFail = errors.New("起こせない")
	if _, err := flow.Ask(target(1), order()); !errors.Is(err, fake.startFail) {
		t.Fatal(err)
	}
	_, status, err := flow.Look()
	if next, _ := fake.state.Next(); err != nil || status != videomake.StatusStopped || next.Failure() == nil {
		t.Fatal(status, err)
	}
}
