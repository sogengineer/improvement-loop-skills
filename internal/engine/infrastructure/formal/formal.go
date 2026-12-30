//declscope:core

// WHY: 止めるのは作業フォルダの場所を持つ物だけ。名前で止めると、人やほかのテーマの検査が落ちる
package formal

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/agentsettings"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
)

const (
	checkLimit     = 30 * domain.Minute
	pollSpan       = domain.Span(5000)
	graceSpan      = domain.Span(2000)
	commandTimeout = 20 * time.Second
	ownerSuffix    = ".owner"
	psColumns      = 4
)

type shell struct{}

type gate struct {
	host    wrap.FormalHost
	tmp     string
	enabled func(cwd string) bool
	signal  func(pid int, sig os.Signal)
	now     func() domain.Instant
	wait    func(context.Context, domain.Span) error
}

func New(compatible bool) wrap.FormalPort {
	enabled := func(cwd string) bool {
		return compatible && agentsettings.New("claude").PluginEnabled(cwd, "proofsniff@proofsniff")
	}
	return gate{host: shell{}, tmp: os.TempDir(), enabled: enabled, signal: send, now: clock.Now, wait: clock.Wait}
}

func (shell) Output(ctx context.Context, argv ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	out, err := bounded.GroupCommand(ctx, argv[0], argv[1:]...).Output()
	return string(out), err
}

func send(pid int, sig os.Signal) {
	if p, err := os.FindProcess(pid); err == nil {
		_ = p.Signal(sig) // WHY: 先に終わったプロセスは、止める物が無い
	}
}

func (g gate) Open(ctx context.Context, cwd, name string, until domain.Instant) (shape.Formal, string) {
	root := filepath.Join(g.tmp, "loopctl-formal")
	if err := os.MkdirAll(root, 0o700); err != nil {
		return shape.Formal{}, wrap.SkipDenied
	}
	// WHY: コンテナの載せ元は実体の場所で返るので、リンクのままだと自分の物と照らせない
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return shape.Formal{}, wrap.SkipDenied
	}
	g.sweepOrphans(ctx, root)
	switch {
	case insideGit(root):
		return shape.Formal{}, wrap.SkipDenied
	case !g.enabled(cwd):
		return shape.Formal{}, wrap.SkipNoPlugin
	}
	if _, err := g.host.Output(ctx, "docker", "info"); err != nil {
		return shape.Formal{}, wrap.SkipNoDocker
	}
	g.dropStaleLock(ctx, nil)
	dir := filepath.Join(root, name)
	owner, err := oslock.TryLock(dir + ownerSuffix)
	if err != nil {
		return shape.Formal{}, wrap.SkipCollision
	}
	w := &watch{gate: g, dir: dir, until: until, from: g.now()}
	watched := func(agent func()) bool {
		w.around(ctx, agent)
		g.release(context.WithoutCancel(ctx), dir, owner)
		return w.expired
	}
	return shape.Formal{Dir: dir, Watch: watched, Outputs: func(method string) (bool, bool) { return outputs(dir, method) }}, ""
}

func (w *watch) around(ctx context.Context, agent func()) {
	running, cancel := context.WithCancel(ctx)
	defer cancel()
	var loop errgroup.Group
	loop.Go(func() error {
		for {
			pause := w.tick(running)
			if err := w.wait(running, pause); err != nil {
				return err
			}
		}
	})
	agent()
	cancel()
	// WHY: 打ち切りのほかで見張りが止まった回は、上限を守れたと言えないので切れたと扱う
	if err := loop.Wait(); !errors.Is(err, context.Canceled) {
		w.expired = true
	}
}

func insideGit(dir string) bool {
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return true
		}
		if dir == filepath.Dir(dir) {
			return false
		}
		dir = filepath.Dir(dir)
	}
}

// WHY: エンジンごと落ちた回の残りがあると、重い検査のロックが残り、後のテーマがぶつかり続ける
func (g gate) sweepOrphans(ctx context.Context, root string) {
	owners, _ := filepath.Glob(filepath.Join(root, "*"+ownerSuffix)) // WHY: 誤りは型の書き損じだけ
	for _, path := range owners {
		if f, err := oslock.TryLock(path); err == nil {
			g.release(ctx, strings.TrimSuffix(path, ownerSuffix), f)
		}
	}
}

// WHY: 片付けられなかった回の控えを消すと、残ったコンテナを次の試行が見つけられない
func (g gate) release(ctx context.Context, dir string, owner *os.File) {
	if _, clean := g.sweep(ctx, dir); clean {
		_ = os.Remove(dir + ownerSuffix) // WHY: 残っても次の回が片付け直すだけ
	}
	_ = owner.Close() // WHY: 閉じられなくても、プロセスの終わりで OS が外す
}

type watch struct {
	gate
	dir         string
	until, from domain.Instant
	made        bool
	expired     bool
}

func (w *watch) tick(ctx context.Context) (pause domain.Span) {
	now, deadline := w.now(), w.until
	// WHY: 見つけた時から数えると見る間隔の分だけ遅れるので、まだ無かった最後の時から数える
	if !w.made {
		_, err := os.Stat(w.dir)
		if w.made = err == nil; !w.made || w.from == 0 {
			w.from = now
		}
	}
	if w.made {
		deadline = min(deadline, w.from.Add(checkLimit))
	}
	if now >= deadline {
		// WHY: 期限を過ぎただけや、返答と同時の打ち切りで切れたと数えると、通った検査が飛ばした扱いになる
		if found, clean := w.sweep(context.WithoutCancel(ctx), w.dir); found || !clean {
			w.expired = true
		}
		return pollSpan
	}
	return min(pollSpan, domain.Span(deadline-now))
}

func (g gate) containers(ctx context.Context, dir string) (mine []string, err error) {
	ids, err := g.host.Output(ctx, "docker", "ps", "-q")
	if err != nil || strings.TrimSpace(ids) == "" {
		return nil, err
	}
	argv := []string{"docker", "inspect", "--format", `{{.Id}}{{range .Mounts}}{{"\t"}}{{.Source}}{{end}}`}
	rows, err := g.host.Output(ctx, append(argv, strings.Fields(ids)...)...)
	if strings.TrimSpace(rows) == "" {
		return nil, err
	}
	// WHY: 消えた物があると誤りだが、残りの行は出る
	for _, row := range strings.Split(rows, "\n") {
		cells := strings.Split(row, "\t")
		if slices.ContainsFunc(cells[1:], func(s string) bool { return s == dir || strings.HasPrefix(s, dir+"/") }) {
			mine = append(mine, cells[0])
		}
	}
	return mine, nil
}

// WHY: 後ろの区切りを見ないと、番号が1で始まる別の回（-1 と -12）まで止める
func mentions(command, dir string) bool {
	for _, rest := range strings.Split(command, dir)[1:] {
		if rest == "" || strings.ContainsRune("/ '\";)", rune(rest[0])) {
			return true
		}
	}
	return false
}

type table struct {
	command  map[int]string
	children map[int][]int
	scripts  map[int]string
}

// WHY: 重い検査のロックを取るのはこの2つの道具だけで、docker を呼ぶのもその中から
func script(word string) bool {
	name := filepath.Base(word)
	return name == "tlc.sh" || name == "lean.sh"
}

// WHY: 止めるのは同じ利用者の物だけだが、ロックの持ち主はほかの利用者でも見落とせない
func (g gate) processes(ctx context.Context) (t table, err error) {
	t = table{command: map[int]string{}, children: map[int][]int{}, scripts: map[int]string{}}
	listed, err := g.host.Output(ctx, "ps", "-A", "-ww", "-o", "pid=,ppid=,uid=,command=")
	for _, row := range strings.Split(listed, "\n") {
		cells := strings.Fields(row)
		if len(cells) < psColumns {
			continue
		}
		pid, perr := strconv.Atoi(cells[0])
		parent, aerr := strconv.Atoi(cells[1])
		if perr != nil || aerr != nil || pid == os.Getpid() {
			continue
		}
		command := strings.Join(cells[psColumns-1:], " ")
		if slices.ContainsFunc(cells[psColumns-1:], script) {
			t.scripts[pid] = command
		}
		if cells[2] == strconv.Itoa(os.Getuid()) {
			t.command[pid] = command
			t.children[parent] = append(t.children[parent], pid)
		}
	}
	return t, err
}

func (t table) under(roots ...int) (out []int) {
	seen := map[int]bool{}
	for queue := slices.Clone(roots); len(queue) > 0; queue = queue[1:] {
		if pid := queue[0]; !seen[pid] {
			seen[pid] = true
			out = append(out, pid)
			queue = append(queue, t.children[pid]...)
		}
	}
	return out
}

// WHY: 場所を持つだけでは人の tail も当たる。落ちた回の残りは親が替わるので、親子では選べない
func (g gate) own(ctx context.Context, dir string) (mine map[int]string, err error) {
	t, err := g.processes(ctx)
	var roots []int
	for pid, command := range t.command {
		words := strings.Fields(command)
		if slices.ContainsFunc(words[:min(2, len(words))], script) && mentions(command, dir) {
			roots = append(roots, pid)
		}
	}
	mine = map[int]string{}
	for _, pid := range t.under(roots...) {
		mine[pid] = t.command[pid]
	}
	return mine, err
}

// WHY: 持ち主を時刻で覚えると、覚える前に替わったロックを消す。道具が居る間は誰の物でも触らない
func (g gate) dropStaleLock(ctx context.Context, killed map[int]string) {
	path := filepath.Join(g.tmp, "proofsniff-heavy.lock")
	before, err := os.Stat(path)
	if err != nil {
		return
	}
	t, err := g.processes(ctx)
	if err != nil {
		return
	}
	// WHY: 道具が先に死んでもコンテナは走り続けるので、残っている間のロックはその持ち主の物
	images, err := g.host.Output(ctx, "docker", "ps", "--format", "{{.Image}}")
	if err != nil || strings.Contains(images, "proofsniff-") {
		return
	}
	for pid, command := range t.scripts {
		if killed[pid] != command {
			return
		}
	}
	// WHY: 聞いている間に作り直されたロックは、今の持ち主の物
	if after, err := os.Stat(path); err == nil && after.ModTime().Equal(before.ModTime()) {
		_ = os.Remove(path) // WHY: 道具が先に消していれば、消す物が無い
	}
}

// WHY: found を clean と混ぜると、止める物が無い回まで検査が切れた扱いになる
func (g gate) sweep(ctx context.Context, dir string) (found, clean bool) {
	ids, _ := g.containers(ctx, dir) // WHY: 聞けたかは、止めた後の問い合わせで見る
	if len(ids) > 0 {
		_, _ = g.host.Output(ctx, append([]string{"docker", "kill"}, ids...)...) // WHY: 止まったかは、この後で聞き直す
	}
	mine, listed := g.own(ctx, dir)
	found = len(ids) > 0 || len(mine) > 0
	if len(mine) > 0 {
		for pid := range mine {
			g.signal(pid, syscall.SIGTERM)
		}
		_ = g.wait(ctx, graceSpan) // WHY: 打ち切られた回は、終わりの片付けがもう1度ここを通る
		// WHY: 親が先に終わると子は場所を持たず見つからないので、覚えた番号を起動の文で照らして止める
		alive, err := g.processes(ctx)
		listed = errors.Join(listed, err)
		for pid, command := range mine {
			if alive.command[pid] == command {
				g.signal(pid, syscall.SIGKILL)
			}
		}
	}
	left, err := g.containers(ctx, dir)
	if len(left) > 0 || err != nil || listed != nil {
		return found, false
	}
	g.dropStaleLock(ctx, mine)
	return found, true
}

// WHY: 飛ばす回は Open を通らないので、ここで片付けないと落ちた回のコンテナが走り続ける
func (g gate) Left(ctx context.Context, name string) string {
	root, err := filepath.EvalSymlinks(filepath.Join(g.tmp, "loopctl-formal"))
	if err != nil {
		return ""
	}
	g.sweepOrphans(ctx, root)
	paths, _ := filepath.Glob(filepath.Join(root, name, "out", "*.txt")) // WHY: 誤りは型の書き損じだけ
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if found := violated.FindString(string(raw)); err == nil && found != "" {
			// WHY: 性質の名だけだと、前に残すと答えた反例と、直した仕様の別の反例が同じ字になる
			said := traceWords(found) + " " + traceWords(explored.FindString(string(raw)))
			if order := traceOrder(string(raw)); order != "" {
				said += ": " + order
			}
			return strings.TrimSpace(said)
		}
	}
	return ""
}

var explored = regexp.MustCompile(`[0-9]+ distinct states`)

// WHY: tlc.sh が反例と呼ぶ物と同じ字。ほかの失敗まで反例と読むと、人が残すと答えた1つで通る
var violated = regexp.MustCompile(`(Invariant|Action property) .* is violated|Temporal properties were violated|Deadlock reached`)

// WHY: 1つの成功で通すと直す前の出力が反例を隠し、手法を見ないと流していない検査が調べたことになる
func outputs(dir, method string) (finished, passed bool) {
	paths, _ := filepath.Glob(filepath.Join(dir, "out", "*.txt")) // WHY: 誤りは型の書き損じだけ
	passed = len(paths) > 0
	tla, lean, broken := false, false, false
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			passed, broken = false, true
			continue
		}
		text := string(raw)
		built := strings.Contains(text, "Build completed successfully")
		ok := built || strings.Contains(text, "No error has been found")
		tla = tla || strings.Contains(text, "distinct states found")
		lean = lean || built
		broken = broken || !ok && !violated.MatchString(text)
		passed = passed && ok
	}
	return !broken && map[string]bool{"tla": tla, "lean": lean, "both": tla && lean}[method], passed
}
