//declscope:core

// WHY: 止めるのは作業フォルダの場所を持つ物だけ。名前で止めると、人やほかのテーマの検査が落ちる
package formal

import (
	"context"
	"errors"
	"os"
	"path/filepath"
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
	heavySuffix    = ".heavy"
	procsSuffix    = ".procs"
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
	dir := filepath.Join(root, name)
	owner, err := oslock.TryLock(dir + ownerSuffix)
	if err != nil {
		return shape.Formal{}, wrap.SkipCollision
	}
	w := &watch{gate: g, dir: dir, until: until}
	watched := func(agent func()) bool {
		w.around(ctx, agent)
		g.release(context.WithoutCancel(ctx), dir, owner)
		return w.expired
	}
	return shape.Formal{Dir: dir, Watch: watched, Outputs: func() (bool, bool) { return outputs(dir) }}, ""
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
	if g.sweep(ctx, dir) {
		_ = os.Remove(dir + heavySuffix) // WHY: 控えが無ければ消す物も無い
		_ = os.Remove(dir + procsSuffix) // WHY: 控えが無ければ消す物も無い
		_ = os.Remove(dir + ownerSuffix) // WHY: 残っても次の回が片付け直すだけ
	}
	_ = owner.Close() // WHY: 閉じられなくても、プロセスの終わりで OS が外す
}

type watch struct {
	gate
	dir         string
	until, from domain.Instant
	expired     bool
}

// WHY: docker の応答は遅くなるので、聞く時間は期限で打ち切り、聞いた後の時刻でもう1度比べる
func (w *watch) tick(ctx context.Context) (pause domain.Span) {
	now, deadline := w.now(), w.until
	if _, err := os.Stat(w.dir); err == nil && w.from == 0 {
		w.from = now
	}
	if w.from != 0 {
		deadline = min(deadline, w.from.Add(checkLimit))
	}
	if now < deadline {
		looking, cancel := context.WithTimeout(ctx, time.Duration(deadline-now)*time.Millisecond)
		defer cancel()
		if ids, _ := w.containers(looking, w.dir); len(ids) > 0 { // WHY: 聞けない回は、次の回がもう1度聞く
			w.keepHeavy(w.dir)
		}
		_, _ = w.observe(looking, w.dir) // WHY: 控えるだけで、止めるのは期限の後
		now = w.now()
	}
	if now >= deadline {
		w.expired = true
		w.sweep(ctx, w.dir)
		return pollSpan
	}
	return min(pollSpan, domain.Span(deadline-now))
}

func (g gate) heavyLock() (path, made string) {
	path = filepath.Join(g.tmp, "proofsniff-heavy.lock")
	if info, err := os.Stat(path); err == nil {
		made = strconv.FormatInt(info.ModTime().UnixNano(), 10)
	}
	return path, made
}

// WHY: 道具は重い検査を同時に1つしか動かさないので、自分のコンテナが動く間のロックは自分の物
func (g gate) keepHeavy(dir string) {
	if _, made := g.heavyLock(); made != "" {
		_ = os.WriteFile(dir+heavySuffix, []byte(made), 0o600) // WHY: 控えられなければロックに触らないだけ
	}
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
}

// WHY: 返すのは、同じ利用者のプロセスの、番号と起動の文と親子
func (g gate) processes(ctx context.Context) (t table, err error) {
	t = table{command: map[int]string{}, children: map[int][]int{}}
	listed, err := g.host.Output(ctx, "ps", "-A", "-ww", "-o", "pid=,ppid=,uid=,command=")
	for _, row := range strings.Split(listed, "\n") {
		cells := strings.Fields(row)
		if len(cells) < psColumns || cells[2] != strconv.Itoa(os.Getuid()) {
			continue
		}
		pid, perr := strconv.Atoi(cells[0])
		parent, aerr := strconv.Atoi(cells[1])
		if perr != nil || aerr != nil || pid == os.Getpid() {
			continue
		}
		t.command[pid] = strings.Join(cells[psColumns-1:], " ")
		t.children[parent] = append(t.children[parent], pid)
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

// WHY: 場所を引数に持つだけでは人の tail も当たる。エンジンの子孫だった物を控え、その控えだけを止める
func (g gate) observe(ctx context.Context, dir string) (mine map[int]string, err error) {
	t, err := g.processes(ctx)
	var roots []int
	kept, _ := os.ReadFile(dir + procsSuffix) // WHY: 控えが無ければ、まだ何も見ていない
	for _, row := range strings.Split(string(kept), "\n") {
		number, command, _ := strings.Cut(row, "\t")
		if pid, perr := strconv.Atoi(number); perr == nil && t.command[pid] == command {
			roots = append(roots, pid)
		}
	}
	for _, pid := range t.under(t.children[os.Getpid()]...) {
		if mentions(t.command[pid], dir) {
			roots = append(roots, pid)
		}
	}
	mine = map[int]string{}
	owned := t.under(roots...)
	rows := make([]string, 0, len(owned))
	for _, pid := range owned {
		mine[pid] = t.command[pid]
		rows = append(rows, strconv.Itoa(pid)+"\t"+mine[pid])
	}
	if err == nil {
		_ = os.WriteFile(dir+procsSuffix, []byte(strings.Join(rows, "\n")), 0o600) // WHY: 控えられなければ、落ちた回の残りを止めないだけ
	}
	if t.building(mine) {
		g.keepHeavy(dir)
	}
	return mine, err
}

// WHY: 道具はロックを取ってから docker を呼び、組み立ての間はコンテナが無い
func (t table) building(mine map[int]string) bool {
	runs := func(command string, at int, names ...string) bool {
		words := strings.Fields(command)
		return len(words) > at && slices.Contains(names, filepath.Base(words[at]))
	}
	for pid, command := range mine {
		if runs(command, 1, "tlc.sh", "lean.sh") &&
			slices.ContainsFunc(t.under(pid), func(child int) bool { return runs(t.command[child], 0, "docker") }) {
			return true
		}
	}
	return false
}

// WHY: 返すのは、止め切れたと確かめられたか
func (g gate) sweep(ctx context.Context, dir string) (clean bool) {
	if ids, _ := g.containers(ctx, dir); len(ids) > 0 { // WHY: 聞けたかは、止めた後の問い合わせで見る
		g.keepHeavy(dir)
		_, _ = g.host.Output(ctx, append([]string{"docker", "kill"}, ids...)...) // WHY: 止まったかは、この後で聞き直す
	}
	mine, listed := g.observe(ctx, dir)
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
		return false
	}
	if path, made := g.heavyLock(); made != "" {
		if kept, err := os.ReadFile(dir + heavySuffix); err == nil && string(kept) == made {
			_ = os.Remove(path) // WHY: 道具が先に消していれば、消す物が無い
		}
	}
	return true
}

// WHY: 1つでも通れば良いとすると、前の成功が、直した後に調べ直していない反例を隠す
func outputs(dir string) (finished, passed bool) {
	paths, _ := filepath.Glob(filepath.Join(dir, "out", "*.txt")) // WHY: 誤りは型の書き損じだけ
	passed = len(paths) > 0
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			passed = false
			continue
		}
		text := string(raw)
		built := strings.Contains(text, "Build completed successfully")
		finished = finished || built || strings.Contains(text, "distinct states found")
		passed = passed && (built || strings.Contains(text, "No error has been found"))
	}
	return finished, passed
}
