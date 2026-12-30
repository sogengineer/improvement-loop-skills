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
		g.sweep(context.WithoutCancel(ctx), dir)
		forget(dir, owner)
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
			w.tick(running)
			if err := w.wait(running, pollSpan); err != nil {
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
			dir := strings.TrimSuffix(path, ownerSuffix)
			g.sweep(ctx, dir)
			forget(dir, f)
		}
	}
}

func forget(dir string, owner *os.File) {
	_ = os.Remove(dir + heavySuffix) // WHY: 控えが無ければ消す物も無い
	_ = os.Remove(dir + ownerSuffix) // WHY: 残っても次の回が片付け直すだけ
	_ = owner.Close()                // WHY: 閉じられなくても、プロセスの終わりで OS が外す
}

type watch struct {
	gate
	dir         string
	until, from domain.Instant
	expired     bool
}

func (w *watch) tick(ctx context.Context) {
	now, deadline := w.now(), w.until
	if _, err := os.Stat(w.dir); err == nil && w.from == 0 {
		w.from = now
	}
	if w.from != 0 {
		deadline = min(deadline, w.from.Add(checkLimit))
	}
	if len(w.containers(ctx, w.dir)) > 0 {
		w.keepHeavy(w.dir)
	}
	if now >= deadline {
		w.expired = true
		w.sweep(ctx, w.dir)
	}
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

func (g gate) containers(ctx context.Context, dir string) (mine []string) {
	ids, err := g.host.Output(ctx, "docker", "ps", "-q")
	if err != nil || strings.TrimSpace(ids) == "" {
		return nil
	}
	argv := []string{"docker", "inspect", "--format", `{{.Id}}{{range .Mounts}}{{"\t"}}{{.Source}}{{end}}`}
	rows, _ := g.host.Output(ctx, append(argv, strings.Fields(ids)...)...) // WHY: 消えた物があると誤りだが残りの行は出る
	for _, row := range strings.Split(rows, "\n") {
		cells := strings.Split(row, "\t")
		if slices.ContainsFunc(cells[1:], func(s string) bool { return s == dir || strings.HasPrefix(s, dir+"/") }) {
			mine = append(mine, cells[0])
		}
	}
	return mine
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

// WHY: 返すのは、同じ利用者の、場所を引数に持つプロセスとその子孫の、番号と起動の文
func (g gate) processes(ctx context.Context, dir string) (mine, all map[int]string) {
	mine, all = map[int]string{}, map[int]string{}
	listed, _ := g.host.Output(ctx, "ps", "-A", "-ww", "-o", "pid=,ppid=,uid=,command=") // WHY: 読めなければ止める物が無い
	children := map[int][]int{}
	var queue []int
	for _, row := range strings.Split(listed, "\n") {
		cells := strings.Fields(row)
		if len(cells) < psColumns || cells[2] != strconv.Itoa(os.Getuid()) {
			continue
		}
		pid, perr := strconv.Atoi(cells[0])
		parent, err := strconv.Atoi(cells[1])
		if perr != nil || err != nil || pid == os.Getpid() {
			continue
		}
		all[pid] = strings.Join(cells[psColumns-1:], " ")
		children[parent] = append(children[parent], pid)
		if mentions(all[pid], dir) {
			queue = append(queue, pid)
		}
	}
	for ; len(queue) > 0; queue = queue[1:] {
		if pid := queue[0]; mine[pid] == "" {
			mine[pid] = all[pid]
			queue = append(queue, children[pid]...)
		}
	}
	return mine, all
}

func (g gate) sweep(ctx context.Context, dir string) {
	if ids := g.containers(ctx, dir); len(ids) > 0 {
		g.keepHeavy(dir)
		_, _ = g.host.Output(ctx, append([]string{"docker", "kill"}, ids...)...) // WHY: 先に終わった物は止める必要が無い
	}
	if mine, _ := g.processes(ctx, dir); len(mine) > 0 {
		for pid := range mine {
			g.signal(pid, syscall.SIGTERM)
		}
		_ = g.wait(ctx, graceSpan) // WHY: 打ち切られた回は、終わりの片付けがもう1度ここを通る
		// WHY: 親が先に終わると子は場所を持たず見つからないので、覚えた番号を起動の文で照らして止める
		_, alive := g.processes(ctx, dir)
		for pid, command := range mine {
			if alive[pid] == command {
				g.signal(pid, syscall.SIGKILL)
			}
		}
	}
	if path, made := g.heavyLock(); made != "" {
		if kept, err := os.ReadFile(dir + heavySuffix); err == nil && string(kept) == made {
			_ = os.Remove(path) // WHY: 道具が先に消していれば、消す物が無い
		}
	}
}

// WHY: 終わったかは状態の数の行、通ったかは誤りなしの行で見る。Lean は組み立ての成功が両方を表す
func outputs(dir string) (finished, passed bool) {
	paths, _ := filepath.Glob(filepath.Join(dir, "out", "*.txt")) // WHY: 誤りは型の書き損じだけ
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		text := string(raw)
		built := strings.Contains(text, "Build completed successfully")
		finished = finished || built || strings.Contains(text, "distinct states found")
		passed = passed || built || strings.Contains(text, "No error has been found")
	}
	return finished, passed
}
