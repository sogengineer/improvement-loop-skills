//declscope:core

package formal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/reply"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: 見張りは別の流れで回るので、試験では間隔の待ちを止め、tick を直に呼んで進める
type fake struct {
	mu         sync.Mutex
	mounts     map[string]string
	ps         string
	dockerDown bool
	now        domain.Instant
	ran        []string
	signals    []string
	killFails  bool
	images     string
}

func (m *fake) Output(_ context.Context, argv ...string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ran = append(m.ran, strings.Join(argv[:min(2, len(argv))], " "))
	switch {
	case argv[0] == "ps":
		return m.ps, nil
	case m.dockerDown:
		return "", errors.New("docker が無い")
	case argv[1] == "ps" && argv[2] == "--format":
		return m.images, nil
	case argv[1] == "ps":
		var ids []string
		for id := range m.mounts {
			ids = append(ids, id)
		}
		return strings.Join(ids, "\n"), nil
	case argv[1] == "inspect":
		var rows []string
		for _, id := range argv[4:] {
			rows = append(rows, id+"\t"+m.mounts[id])
		}
		return strings.Join(rows, "\n"), nil
	case argv[1] == "kill":
		if m.killFails {
			return "", errors.New("止められない")
		}
		for _, id := range argv[2:] {
			delete(m.mounts, id)
		}
	}
	return "", nil
}

func newGate(t *testing.T, m *fake) gate {
	t.Helper()
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return gate{host: m, tmp: tmp, enabled: func(string) bool { return true },
		signal: func(pid int, sig os.Signal) { m.signals = append(m.signals, fmt.Sprintf("%d:%v", pid, sig)) },
		now:    func() domain.Instant { return m.now },
		wait: func(ctx context.Context, d domain.Span) error {
			if d == pollSpan {
				<-ctx.Done()
			}
			return ctx.Err()
		}}
}

// WHY: 走っている見張りが替え玉を同時に触らないよう、片付けの中身だけを確かめる回は期限を遠くする
func open(t *testing.T, g gate, name string) (string, func(func()) bool, string) {
	t.Helper()
	run, skip := g.Open(context.Background(), "/w", name, domain.Instant(domain.Minute))
	return run.Dir, run.Watch, skip
}

func row(pid, parent, uid int, command string) string {
	return fmt.Sprintf("%d %d %d %s\n", pid, parent, uid, command)
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestTheDeadlineIsNeverLaterThanTheLeaseAndOnlyOwnThingsStop(t *testing.T) {
	const start = domain.Instant(1000)
	uid := os.Getuid()
	for name, until := range map[string]domain.Instant{"リースが先": start.Add(checkLimit / 2), "30分が先": start.Add(2 * checkLimit)} {
		m := &fake{now: start}
		g := newGate(t, m)
		dir := filepath.Join(g.tmp, "r1-t-1")
		put(t, filepath.Join(dir, "report.md"), "")
		m.mounts = map[string]string{"mine": dir + "/lean", "other": dir + "2", "theirs": "/elsewhere"}
		m.ps = row(10, os.Getpid(), uid, "bash tlc.sh "+dir+" Spec.tla") + row(11, 10, uid, "docker run") +
			row(20, os.Getpid(), uid, "bash tlc.sh "+dir+"2 Spec.tla") + row(30, 1, uid+1, "cat "+dir+"/out/a.txt")
		w := &watch{gate: g, dir: dir, until: until}
		deadline := min(until, start.Add(checkLimit))
		w.tick(context.Background())
		m.now = deadline - 1
		w.tick(context.Background())
		if w.expired || len(m.signals) != 0 || m.mounts["mine"] == "" {
			t.Fatalf("%s: 期限の前に止めた %v", name, m.signals)
		}
		m.now = deadline
		w.tick(context.Background())
		slices.Sort(m.signals)
		want := []string{"10:killed", "10:terminated", "11:killed", "11:terminated"}
		if !w.expired || !slices.Equal(m.signals, want) || m.mounts["mine"] != "" || m.mounts["other"] == "" || m.mounts["theirs"] == "" {
			t.Fatalf("%s: %v %v %v", name, w.expired, m.signals, m.mounts)
		}
	}
}

func TestTheNextAttemptSweepsWhatACrashedOneLeftButNotALiveOne(t *testing.T) {
	m := &fake{}
	g := newGate(t, m)
	root := filepath.Join(g.tmp, "loopctl-formal")
	dir, lock := filepath.Join(root, "r1-t-1"), filepath.Join(g.tmp, "proofsniff-heavy.lock")
	put(t, dir+ownerSuffix, "")
	m.mounts = map[string]string{"left": dir}
	if err := os.Mkdir(lock, 0o700); err != nil {
		t.Fatal(err)
	}
	g.sweepOrphans(context.Background(), root)
	if len(m.mounts) != 0 || exists(lock) || exists(dir+ownerSuffix) {
		t.Fatalf("残りを片付けていない: %v", m.mounts)
	}
	live, watched, skip := open(t, g, "r1-u-1")
	if skip != "" {
		t.Fatal(skip)
	}
	if _, _, skip := open(t, g, "r1-u-1"); skip != wrap.SkipCollision {
		t.Fatalf("持ち主がいるのに %q", skip)
	}
	if !exists(live + ownerSuffix) {
		t.Fatal("走っている回を残りとして片付けた")
	}
	if watched(func() {}) || exists(live+ownerSuffix) {
		t.Fatal("終わりの片付けが無い")
	}
}

func TestSomeoneElsesHeavyLockIsLeftAlone(t *testing.T) {
	m := &fake{}
	g := newGate(t, m)
	dir, lock := filepath.Join(g.tmp, "work"), filepath.Join(g.tmp, "proofsniff-heavy.lock")
	// WHY: コンテナを残さないと、直す前の作りがロックを控えず、この穴を確かめられない
	m.mounts = map[string]string{"mine": dir}
	m.ps = row(50, 1, os.Getuid()+1, "bash /p/tools/tlc.sh /elsewhere Spec.tla")
	if err := os.Mkdir(lock, 0o700); err != nil {
		t.Fatal(err)
	}
	g.sweep(context.Background(), dir)
	if !exists(lock) || len(m.signals) != 0 {
		t.Fatalf("ほかの検査のロックを消したか、止めた: %v", m.signals)
	}
}

func TestAnUnusableMachineSkipsWithoutStartingAnything(t *testing.T) {
	for want, broken := range map[string]func(*fake, *gate){
		wrap.SkipNoPlugin: func(_ *fake, g *gate) { g.enabled = func(string) bool { return false } },
		wrap.SkipNoDocker: func(m *fake, _ *gate) { m.dockerDown = true },
		wrap.SkipDenied:   func(_ *fake, g *gate) { put(t, filepath.Join(g.tmp, ".git"), "") },
	} {
		m := &fake{}
		g := newGate(t, m)
		broken(m, &g)
		dir, _, got := open(t, g, "r1-t-1")
		if got != want || dir != "" || slices.ContainsFunc(m.ran, func(c string) bool { return c != "docker info" }) {
			t.Fatalf("%s: %q %v", want, got, m.ran)
		}
	}
}

func TestTheWorkFolderIsOutsideEveryRepositoryAndLeftToTheTool(t *testing.T) {
	g := newGate(t, &fake{})
	dir, watched, skip := open(t, g, "r1-t-1")
	if skip != "" || insideGit(dir) || !strings.HasPrefix(dir, g.tmp+"/") || exists(dir) {
		t.Fatalf("%q %q", dir, skip)
	}
	watched(func() {})
}

func TestAnEarlierPassDoesNotCoverALaterCounterexample(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "out", "a.txt"), "12 distinct states found\nNo error has been found\n")
	put(t, filepath.Join(dir, "out", "b.txt"), "Invariant Safe is violated.\n30 distinct states found\n")
	if _, passed := outputs(dir, "tla"); passed {
		t.Fatal("前の成功が、反例の出た検査を隠す")
	}
}

func TestOnlyProcessesTheEngineStartedAreStopped(t *testing.T) {
	m := &fake{}
	g := newGate(t, m)
	dir, uid := filepath.Join(g.tmp, "r1-t-1"), os.Getuid()
	m.ps = row(10, os.Getpid(), uid, "bash tlc.sh "+dir+" Spec.tla") + row(40, 1, uid, "tail -f "+dir+"/out/a.txt") + row(41, 40, uid, "less")
	g.sweep(context.Background(), dir)
	slices.Sort(m.signals)
	if want := []string{"10:killed", "10:terminated"}; !slices.Equal(m.signals, want) {
		t.Fatalf("人が起こしたプロセスまで止めた: %v", m.signals)
	}
}

func TestTheLockTakenBeforeAContainerStartsIsReleasedAfterACrash(t *testing.T) {
	m := &fake{}
	g := newGate(t, m)
	root, uid := filepath.Join(g.tmp, "loopctl-formal"), os.Getuid()
	dir, lock := filepath.Join(root, "r1-t-1"), filepath.Join(g.tmp, "proofsniff-heavy.lock")
	put(t, dir+ownerSuffix, "")
	if err := os.Mkdir(lock, 0o700); err != nil {
		t.Fatal(err)
	}
	script := "bash /p/tools/tlc.sh " + dir + " Spec.tla"
	m.ps = row(10, os.Getpid(), uid, script) + row(11, 10, uid, script) + row(12, 11, uid, "docker build -q -t x .")
	w := &watch{gate: g, dir: dir, until: domain.Instant(domain.Minute)}
	w.tick(context.Background())
	m.ps = ""
	g.sweepOrphans(context.Background(), root)
	if exists(lock) {
		t.Fatal("組み立ての間に落ちた回のロックが残る")
	}
}

func TestAFailedSweepIsTriedAgain(t *testing.T) {
	m := &fake{killFails: true}
	g := newGate(t, m)
	root := filepath.Join(g.tmp, "loopctl-formal")
	dir, lock := filepath.Join(root, "r1-t-1"), filepath.Join(g.tmp, "proofsniff-heavy.lock")
	put(t, dir+ownerSuffix, "")
	m.mounts = map[string]string{"left": dir}
	if err := os.Mkdir(lock, 0o700); err != nil {
		t.Fatal(err)
	}
	g.sweepOrphans(context.Background(), root)
	if !exists(lock) || !exists(dir+ownerSuffix) {
		t.Fatal("コンテナが残るのに、控えかロックを外した")
	}
	m.killFails = false
	g.sweepOrphans(context.Background(), root)
	if len(m.mounts) != 0 || exists(lock) || exists(dir+ownerSuffix) {
		t.Fatalf("次の回が片付けていない: %v", m.mounts)
	}
}

func TestOnlyAFinishedOutputOfTheMethodCountsAsChecked(t *testing.T) {
	for _, c := range []struct {
		method, text     string
		finished, passed bool
	}{
		{"tla", "starting", false, false},
		{"tla", "Invariant Safe is violated.\n12 distinct states found\n", true, false},
		{"tla", "12 distinct states found", false, false},
		{"tla", "No error has been found\n", false, true},
		{"lean", "Build completed successfully.\n", true, true},
		{"lean", "error: build failed\n", false, false},
		{"tla", "Build completed successfully.\n", false, true},
		{"both", "Build completed successfully.\n", false, true},
		{"both", "12 distinct states found\nNo error has been found\n", false, true},
	} {
		dir := t.TempDir()
		put(t, filepath.Join(dir, "out", "a.txt"), c.text)
		if finished, passed := outputs(dir, c.method); finished != c.finished || passed != c.passed {
			t.Fatalf("%s %q: %v %v", c.method, c.text, finished, passed)
		}
	}
}

func TestAFailureThatIsNotACounterexampleIsNeverExcused(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "out", "a.txt"), "Invariant Safe is violated.\n30 distinct states found\n")
	put(t, filepath.Join(dir, "out", "b.txt"), "Build completed successfully.\n")
	put(t, filepath.Join(dir, "out", "c.txt"), "error: build failed\n")
	if finished, _ := outputs(dir, "both"); finished {
		t.Fatal("反例の陰で、落ちた検査が終わった物になる")
	}
}

func TestTheOutputOfACrashedAttemptIsReadWithoutOpeningAgain(t *testing.T) {
	m := &fake{}
	g := newGate(t, m)
	dir := filepath.Join(g.tmp, "loopctl-formal", "r1-t-1")
	if got := g.Left(context.Background(), "r1-t-1"); got != "" {
		t.Fatalf("作業フォルダが無いのに %q", got)
	}
	put(t, dir+ownerSuffix, "")
	put(t, filepath.Join(dir, "out", "a.txt"), "Invariant Safe is violated.\n30 distinct states found\n")
	m.mounts = map[string]string{"left": dir}
	if got := g.Left(context.Background(), "r1-t-1"); got != "Invariant Safe is violated 30 distinct states" || len(m.mounts) != 0 {
		t.Fatalf("%q %v", got, m.mounts)
	}
}

// WHY: 出力から作る順番は同じ字のまま問い直すので、記号が1つでも残ると問いが人に届かない
func TestTheOrderReadFromAnOutputCanBeAskedAgainInPlainWords(t *testing.T) {
	const output = "Error: Invariant NoDoubleOwner2 is violated.\nError: The behavior up to this point is:\n" +
		"State 1: <Initial predicate>\n/\\ owners = 0\n/\\ lock_file = \"/tmp/a.lock\"\n/\\ proof = {}\n\n" +
		"State 2: <TakeLock(p1) line 5, col 9 to line 5, col 42 of module Own>\n/\\ owners = 2\n/\\ lock_file = \"/tmp/a.lock\"\n" +
		"/\\ proof = [aB_1 |-> <<\"x.go\", \"#3\", -1>>,\n  deadbeef9 |-> TRUE]\n\n" +
		"Back to state 1: <Next line 6, col 1 to line 6, col 9 of module Own>\n\n30 distinct states found\n"
	g := newGate(t, &fake{})
	put(t, filepath.Join(g.tmp, "loopctl-formal", "r1-t-1", "out", "a.txt"), output)
	order := g.Left(context.Background(), "r1-t-1")
	const want = "Invariant No Double Owner 2 is violated 30 distinct states: Initial predicate owners 0 lock file tmp a lock" +
		" → Take Lock p 1 owners 2 a B 1 x go 3 -1 deadbeef 9 TRUE → Back to state 1 Next line 6 col 1 to line 6 col 9 of module Own"
	if order != want {
		t.Fatalf("起きる順番が違う:\n%q\n%q", order, want)
	}
	quoted, err := json.Marshal(order)
	if err != nil {
		t.Fatal(err)
	}
	answer := "```loop-result\n" + `{"design":{"document":"d","premises":[],"criteria":[{"id":"c1","text":"t","verify":"v"}],` +
		`"slices":[{"id":"s1","title":"t","files":["a_test.go"],"criteria":["c1"]}],` +
		`"formal_check":{"verdict":"skipped","reason":"r","target":"t","skip":"no_docker",` +
		`"counterexamples":[{"order":` + string(quoted) + `,"state":"open","criterion":"c1","test":"a_test.go"}]}},` +
		`"questions":[{"id":"formal-check-left","kind":"decision","title":"t","premise":` + string(quoted) + `,"why":"w","recommended":"stop",` +
		`"choices":[{"id":"proceed","label":"a","effect":"b"},{"id":"stop","label":"c","effect":"d"}]}]}` + "\n```"
	for _, l := range []message.Language{message.Japanese, message.English} {
		if _, problems := reply.CheckFormalAt("d", "", l)(domain.StepDesign, answer); len(problems) != 0 {
			t.Errorf("問い直せない: %q", problems)
		}
		// WHY: 問わない反例の順番も、後でエンジンが問う時の字になる
		fixed := strings.Replace(answer[:strings.Index(answer, `,"questions"`)]+"}\n```", `"state":"open"`, `"state":"fixed"`, 1)
		if _, problems := reply.CheckFormalAt("d", "", l)(domain.StepDesign, strings.Replace(fixed, string(quoted), `"see a/b/c.go"`, 1)); len(problems) == 0 {
			t.Error("パスのある順番が、後で問い直せないまま記録に残る")
		}
		if _, problems := reply.CheckFormalAt("d", "", l)(domain.StepDesign, fixed); len(problems) != 0 {
			t.Errorf("普通の言葉の順番が断られる: %q", problems)
		}
	}
}

func TestTheHeavyLockStaysWhileAnyCheckContainerRuns(t *testing.T) {
	m := &fake{images: "proofsniff-lean:abc\n"}
	g := newGate(t, m)
	lock := filepath.Join(g.tmp, "proofsniff-heavy.lock")
	if err := os.Mkdir(lock, 0o700); err != nil {
		t.Fatal(err)
	}
	g.dropStaleLock(context.Background(), nil)
	if !exists(lock) {
		t.Fatal("ほかの検査のコンテナが動いているのに、ロックを外した")
	}
}

func TestTheLimitCountsFromBeforeTheFolderWasSeen(t *testing.T) {
	const start = domain.Instant(1000)
	m := &fake{now: start}
	g := newGate(t, m)
	dir := filepath.Join(g.tmp, "r1-t-1")
	w := &watch{gate: g, dir: dir, until: start.Add(2 * checkLimit)}
	w.tick(context.Background())
	put(t, filepath.Join(dir, "report.md"), "")
	m.now = start.Add(pollSpan)
	w.tick(context.Background())
	m.mounts = map[string]string{"mine": dir}
	m.now = start.Add(checkLimit)
	w.tick(context.Background())
	if !w.expired {
		t.Fatal("フォルダができてから30分を超えても止めない")
	}
}

func TestPassingTheLimitWithNothingToStopIsNotACutOffCheck(t *testing.T) {
	m := &fake{now: domain.Instant(domain.Minute)}
	g := newGate(t, m)
	dir := filepath.Join(g.tmp, "r1-t-1")
	w := &watch{gate: g, dir: dir, until: domain.Instant(domain.Minute)}
	w.tick(context.Background())
	if w.expired {
		t.Fatal("止める物が無いのに、上限で切れた扱いになる")
	}
	m.mounts = map[string]string{"late": dir}
	w.tick(context.Background())
	w.tick(context.Background())
	if !w.expired || len(m.mounts) != 0 {
		t.Fatalf("期限の後に走った検査を止めていないか、切れたことを忘れた: %v", m.mounts)
	}
}

func TestAScriptStartedAfterTheLastLookIsStoppedByTheNextAttempt(t *testing.T) {
	m := &fake{}
	g := newGate(t, m)
	root, uid := filepath.Join(g.tmp, "loopctl-formal"), os.Getuid()
	dir := filepath.Join(root, "r1-t-1")
	put(t, dir+ownerSuffix, "")
	m.ps = row(10, 1, uid, "bash /p/tools/tlc.sh "+dir+" Spec.tla") + row(11, 10, uid, "docker build -q -t x .")
	g.sweepOrphans(context.Background(), root)
	slices.Sort(m.signals)
	if want := []string{"10:killed", "10:terminated", "11:killed", "11:terminated"}; !slices.Equal(m.signals, want) {
		t.Fatalf("落ちた回のプロセスが残る: %v", m.signals)
	}
}
