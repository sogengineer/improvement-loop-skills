package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"
)

type childTarget struct {
	goos, goarch string
}

// WHY: 1つの OS だけで読むと、実行した機械によって違反の数が変わる
var childTargets = []childTarget{{"darwin", "arm64"}, {"darwin", "amd64"}, {"linux", "amd64"}, {"linux", "arm64"}, {"windows", "amd64"}, {"windows", "arm64"}}

//declscope:shared
const childEnv = "GORULES_CHILD"

// WHY: 子が固まっても lint 全体が止まらないよう、子ごとに待つ上限を置く
const childTimeout = 10 * time.Minute

type childView struct {
	Violations []Violation `json:"violations"`
	Included   []string    `json:"included"`
}

type childInput struct {
	Root   string `json:"root"`
	Config Config `json:"config"`
}

// WHY: 標準ライブラリの読み手（go/importer）は起動時の環境変数 GOOS で OS を決めるので、OS ごとに自分自身を子のプロセスとして起こして読ませる（go/build の設定は書き換えない）
type childStarter struct {
	exe     string
	timeout time.Duration
	env     []string
}

func childSelfStarter() childStarter {
	exe, err := os.Executable()
	if err != nil {
		exe = os.Args[0]
	}
	return childStarter{exe: exe}
}

type childRun struct {
	cmd            *exec.Cmd
	ctx            context.Context
	cancel         context.CancelFunc
	limit          time.Duration
	stdout, stderr *bytes.Buffer
}

// WHY: 子は start で全部起こしてから wait で順に待つので、goroutine を書かずに OS を並列に読める（gorules は標準ライブラリだけで、errgroup は入れない）
func (r childStarter) start(root string, cfg Config, target childTarget) (*childRun, error) {
	input, err := json.Marshal(childInput{Root: root, Config: cfg})
	if err != nil {
		return nil, fmt.Errorf("設定を子に渡せない: %w", err)
	}
	limit := r.timeout
	if limit == 0 {
		limit = childTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	run := &childRun{ctx: ctx, cancel: cancel, limit: limit, stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}}
	run.cmd = exec.CommandContext(ctx, r.exe)
	// WHY: cgo の有効・無効は親の環境と OS で変わり、読むファイルがずれるので 0 に固定する
	base := r.env
	if base == nil {
		base = os.Environ()
	}
	env := append(childEnvWithout(base, "GOOS", "GOARCH", "CGO_ENABLED", childEnv), "GOOS="+target.goos, "GOARCH="+target.goarch, "CGO_ENABLED=0", childEnv+"=1")
	run.cmd.Env, run.cmd.WaitDelay = env, time.Second
	run.cmd.Stdin = bytes.NewReader(input)
	run.cmd.Stdout = run.stdout
	run.cmd.Stderr = run.stderr
	if err := run.cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("子のプロセスを起こせない: %w", err)
	}
	return run, nil
}

func (c *childRun) wait() (childView, error) {
	defer c.cancel()
	if err := c.cmd.Wait(); err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		if c.ctx.Err() != nil {
			return childView{}, fmt.Errorf("子のプロセスが %s 以内に終わらず止めた", c.limit)
		}
		return childView{}, fmt.Errorf("子のプロセスが落ちた: %w: %s", err, strings.TrimSpace(c.stderr.String()))
	}
	var view childView
	if err := json.Unmarshal(c.stdout.Bytes(), &view); err != nil {
		return childView{}, fmt.Errorf("子の出力を読めない: %w", err)
	}
	return view, nil
}

func (r childStarter) read(root string, cfg Config, target childTarget) (childView, error) {
	run, err := r.start(root, cfg, target)
	if err != nil {
		return childView{}, err
	}
	return run.wait()
}

func childEnvWithout(env []string, names ...string) []string {
	var out []string
	for _, kv := range env {
		keep := true
		for _, name := range names {
			if strings.HasPrefix(kv, name+"=") {
				keep = false
			}
		}
		if keep {
			out = append(out, kv)
		}
	}
	return out
}

func childLintView(root string, cfg Config) childView {
	view := childView{}
	p := Load(root)
	for _, f := range p.Files {
		if f.Included {
			view.Included = append(view.Included, f.Path)
		}
	}
	view.Violations = childSortUnique(lintProgram(p, root, cfg))
	return view
}

//declscope:shared
func runChild(in io.Reader, out io.Writer) int {
	var input childInput
	if err := json.NewDecoder(in).Decode(&input); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "入力を読めない:", err) // WHY: 標準エラーに書けないときは伝える先が無く、終了コード 2 で親に伝わる
		return 2
	}
	if err := json.NewEncoder(out).Encode(childLintView(input.Root, input.Config)); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "出力を書けない:", err) // WHY: 標準エラーに書けないときは伝える先が無く、終了コード 2 で親に伝わる
		return 2
	}
	return 0
}

func childLoadFailure(target childTarget, err error) Violation {
	return Violation{Path: ".", Line: 0, Rule: loadRule, Message: "OS " + target.goos + "/" + target.goarch + " の読み込みに失敗: " + err.Error() + "。" + fixOf(loadRule)}
}

//declscope:shared
func childLint(root string, cfg Config) []Violation {
	return childLintWith(childSelfStarter(), root, cfg)
}

func childLintWith(r childStarter, root string, cfg Config) []Violation {
	runs := make([]*childRun, len(childTargets))
	starts := make([]error, len(childTargets))
	for i, target := range childTargets {
		runs[i], starts[i] = r.start(root, cfg, target)
	}
	var views []childView
	var failed []Violation
	for i, target := range childTargets {
		if starts[i] != nil {
			failed = append(failed, childLoadFailure(target, starts[i]))
			continue
		}
		view, err := runs[i].wait()
		if err != nil {
			failed = append(failed, childLoadFailure(target, err))
			continue
		}
		views = append(views, view)
	}
	return childSortUnique(append(childMergeViews(views), failed...))
}

type childViolationKey struct {
	path, rule, message string
	line                int
}

func childMergeViews(views []childView) []Violation {
	reported := map[childViolationKey]int{}
	var order, loads []Violation
	for _, view := range views {
		for _, v := range view.Violations {
			// WHY: [load] まで全 OS に共通の分だけ残すと、1つの OS だけの型の誤りが黙って消える
			if v.Rule == loadRule {
				loads = append(loads, v)
				continue
			}
			key := childViolationKey{v.Path, v.Rule, v.Message, v.Line}
			if reported[key] == 0 {
				order = append(order, v)
			}
			reported[key]++
		}
	}
	var out []Violation
	for _, v := range order {
		seen, need := reported[childViolationKey{v.Path, v.Rule, v.Message, v.Line}], 0
		for _, view := range views {
			if inSet(view.Included, v.Path) {
				need++
			}
		}
		if need == 0 {
			need = 1
		}
		if seen >= need {
			out = append(out, v)
		}
	}
	return childSortUnique(append(out, loads...))
}

func childSortUnique(out []Violation) []Violation {
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Rule != b.Rule {
			return a.Rule < b.Rule
		}
		return a.Message < b.Message
	})
	unique := out[:0]
	for i, v := range out {
		if i == 0 || v != out[i-1] {
			unique = append(unique, v)
		}
	}
	return unique
}
