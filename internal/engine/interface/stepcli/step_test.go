//declscope:core

package stepcli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/agent"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/check"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/outcomefile"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/publish"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/stepfile"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/worktree"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const fakeGh = `#!/usr/bin/env bash
d="$FAKE_GH_DIR"
case "$1 $2" in
"pr list")
  [ -f "$d/pr" ] || { case "$*" in *" -q "*) ;; *) echo '[]' ;; esac; exit 0; }
  read -r n state draft base < "$d/pr"
  case "$*" in
  *" -q "*) [ "$state" = OPEN ] && printf 'https://example.test/pr/%s\t%s\t%s\n' "$n" "$draft" "$base" ;;
  *) oid=$(git ls-remote origin "refs/heads/$4" | cut -f1)
     printf '[{"number":%s,"state":"%s","isDraft":%s,"headRefOid":"%s"}]\n' "$n" "$state" "$draft" "$oid" ;;
  esac ;;
"pr create")
  base=""
  while [ $# -gt 0 ]; do case "$1" in --base) base="$2";; esac; shift; done
  echo "1 OPEN true $base" > "$d/pr"; echo x >> "$d/creates"; echo "https://example.test/pr/1" ;;
"api --paginate")
  case "$3" in *actions/runs*) echo '{"workflow_runs":[{"id":1,"name":"ci","status":"completed","conclusion":"success","run_attempt":1}]}' ;; *) echo '{}' ;; esac ;;
*) echo "fake gh: $*" >&2; exit 9 ;;
esac
`

type world struct {
	env     []string
	home    string
	project string
	state   string
	bin     string
	entries []domain.Entry
}

func git(t *testing.T, env []string, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func put(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}

// WHY: PATH の頭に偽の gh を置かないと、付属のスクリプトが本物の GitHub に PR を作る
func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{home: t.TempDir()}
	tmp := t.TempDir()
	w.bin, w.state = filepath.Join(tmp, "bin"), filepath.Join(tmp, "gh")
	if err := os.MkdirAll(w.state, 0o755); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(w.bin, "gh"), fakeGh, 0o755)
	w.env = append(os.Environ(), "HOME="+w.home, "FAKE_GH_DIR="+w.state, "PATH="+w.bin+":"+os.Getenv("PATH"),
		"GIT_CONFIG_GLOBAL="+filepath.Join(w.home, "none"), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	origin := filepath.Join(tmp, "origin.git")
	w.project = filepath.Join(w.home, "project")
	if err := os.MkdirAll(w.project, 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, w.env, tmp, "init", "-q", "--bare", "-b", "main", origin)
	git(t, w.env, w.project, "init", "-q", "-b", "main")
	git(t, w.env, w.project, "remote", "add", "origin", origin)
	put(t, filepath.Join(w.project, "a.txt"), "a\n", 0o644)
	git(t, w.env, w.project, "add", ".")
	git(t, w.env, w.project, "commit", "-q", "-m", "base")
	git(t, w.env, w.project, "push", "-q", "origin", "main")
	return w
}

func (w *world) build(t *testing.T, cwd string, agentBody string) builder {
	plan := filepath.Join(w.bin, "plan.sh")
	run := filepath.Join(w.bin, "run.sh")
	put(t, plan, "#!/bin/sh\necho '- 判定: すべて回す（検査の表を変えた）'\necho '| G1 一つ目 | 回す | go の組 |'\necho '| G2 二つ目 | 回す | go の組 |'\n", 0o755)
	put(t, run, "#!/bin/sh\necho '失敗: G2（終了コード 1）'\nexit 1\n", 0o755)
	ag := filepath.Join(w.bin, "agent.sh")
	put(t, ag, "#!/bin/sh\ncat >/dev/null\n"+agentBody+"\n", 0o755)
	var waited domain.Instant
	return func(o shape.Order) (wrap.Deps, error) {
		return wrap.Deps{
			Worktree:  worktree.NewWorktree(o.Project, "main"),
			Publisher: publish.NewPublisher(filepath.Join(w.bin, "gh"), "", cwd, "main", w.env),
			Checks:    check.NewChecks([]string{plan}, []string{run}, w.env, clock.Now, check.Commands{}),
			Agent:     agent.NewAgent([]string{ag}, w.env),
			Outcomes:  outcomefile.NewWriter(),
			CheckReply: func(domain.StepID, string) (*result.Step, []string) {
				return &result.Step{Implement: &result.Implement{}}, nil
			},
			RenderBrief: func(id domain.StepID, _ wrap.BriefInputs) (string, error) { return "依頼 " + string(id), nil },
			Entries:     func() ([]domain.Entry, error) { return w.entries, nil },
			MainRef:     "main",
			Now:         func() domain.Instant { return waited },
			Wait:        func(_ context.Context, d domain.Span) error { waited += domain.Instant(d); return nil },
		}, nil
	}
}

func (w *world) order(t *testing.T, step, cwd string) (orderPath, outPath string) {
	t.Helper()
	dir := t.TempDir()
	outPath = filepath.Join(dir, "out.json")
	raw, err := stepfile.EncodeOrder(stepfile.Order{Loop: dir, Project: w.project, Round: 1, Lane: "r1/t", Token: 3, Step: step, Theme: "t", Attempt: 1, Model: "m", Cwd: cwd, ResultPath: outPath})
	if err != nil {
		t.Fatal(err)
	}
	orderPath = filepath.Join(dir, "order.json")
	put(t, orderPath, string(raw), 0o600)
	return orderPath, outPath
}

func (w *world) step(t *testing.T, b builder, step, cwd string) stepfile.Outcome {
	t.Helper()
	orderPath, outPath := w.order(t, step, cwd)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--order", orderPath}, &stdout, &stderr, b, func() (func(), error) { return func() {}, nil }); code != 0 {
		t.Fatalf("%s: 終了コード %d: %s", step, code, stderr.String())
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	o, err := stepfile.DecodeOutcome(raw)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestImplementCheckAndPublishRunThroughRealGitAndAFakeGitHub(t *testing.T) {
	w := newWorld(t)
	cwd := filepath.Join(w.home, "theme")
	b := w.build(t, cwd, `echo work > new.txt; git add new.txt; git commit -q -m work; echo '{"type":"result","result":"済","usage":{"input_tokens":1,"output_tokens":2}}'`)

	impl := w.step(t, b, "implement", cwd)
	if impl.Reason != "reply_recorded" || len(impl.StepResult.Implement.Commits) != 1 || impl.StepResult.Implement.Files[0] != "new.txt" || !impl.StepResult.Implement.Merged || impl.Usage.Output != 2 {
		t.Fatalf("実装 %+v", impl)
	}
	chk := w.step(t, b, "check", cwd)
	if chk.StepResult.Check.Passed || len(chk.Checks) != 1 || chk.Checks[0].Check != "G1,G2" || chk.Checks[0].Passed || chk.StepResult.Check.Tree == "" ||
		!strings.Contains(chk.StepResult.Check.Failures, "G2（終了コード 1）") {
		t.Fatalf("検査 %+v %+v", chk.StepResult.Check, chk.Checks)
	}
	if chk.Checks[0].FullRunReason != "検査の表を変えた" {
		t.Fatalf("すべて回す理由が届かない: %+v", chk.Checks)
	}
	if p := w.step(t, b, "publish", cwd).StepResult.Publish; p.Number != 0 || p.Tree == "" {
		t.Fatalf("検査を通る前の公開: %+v", p)
	}
	if _, err := os.Stat(filepath.Join(w.state, "creates")); !os.IsNotExist(err) {
		t.Fatalf("検査を通る前に PR を作った: %v", err)
	}
	stamp := domain.NewStamp(1, 1, "r1/t", 2)
	passed, err := domain.NewJudgedEntry(stamp, domain.NewRun(domain.StepCheck, domain.NewTarget("t", ""), 1), domain.GatePass, false, "{}")
	if err != nil {
		t.Fatal(err)
	}
	w.entries = []domain.Entry{domain.NewCheckRanEntry(stamp, "G1,G2", chk.StepResult.Check.Tree, true, 1, ""), passed}
	for i := 0; i < 3; i++ {
		pub := w.step(t, b, "publish", cwd)
		if p := pub.StepResult.Publish; p.Number != 1 || p.State != "draft" || p.Head == "" || p.Refused != "" {
			t.Fatalf("公開 %d: %+v", i, p)
		}
	}
	made, err := os.ReadFile(filepath.Join(w.state, "creates"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(made), "x") != 1 {
		t.Fatalf("PR が %d 本", strings.Count(string(made), "x"))
	}
}

func TestAWrongFormatVersionDoesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "order.json")
	put(t, path, `{"format":99}`, 0o600)
	var out, errOut bytes.Buffer
	called := false
	b := func(shape.Order) (wrap.Deps, error) { called = true; return wrap.Deps{}, nil }
	if code := run([]string{"--order", path}, &out, &errOut, b, func() (func(), error) { return func() {}, nil }); code != 0 || called {
		t.Fatalf("終了コード %d・組み立て %v", code, called)
	}
}

func TestOnlyTheOrderArgumentIsAccepted(t *testing.T) {
	var out, errOut bytes.Buffer
	for _, args := range [][]string{nil, {"--order"}, {"--order", "a", "b"}, {"--other", "a"}} {
		if code := run(args, &out, &errOut, nil, func() (func(), error) { return func() {}, nil }); code != exitUsage {
			t.Fatalf("%v: %d", args, code)
		}
	}
}

func TestNoSignalEndsWithoutStarting(t *testing.T) {
	var out, errOut bytes.Buffer
	b := func(shape.Order) (wrap.Deps, error) { t.Fatal("始めてしまった"); return wrap.Deps{}, nil }
	if code := run([]string{"--order", "x"}, &out, &errOut, b, func() (func(), error) { return nil, errors.New("合図なし") }); code != 0 {
		t.Fatalf("終了コード %d", code)
	}
}
