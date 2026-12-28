//go:build unix

//declscope:namespace real

package scenario

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
	"github.com/sogengineer/improvement-loop-skills/internal/scenario/script"
)

const (
	realLimit  = 120 * time.Second
	realRunner = "loopctl"
)

var (
	realBuild     sync.Once
	realBinary    string
	realBuildFail error
)

const realClock = `package clock

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

var skipped atomic.Int64

func Sleep(d time.Duration) { time.Sleep(d) }

func Wait(ctx context.Context, span domain.Span) error {
	skipped.Add(int64(span))
	return ctx.Err()
}

func Now() domain.Instant { return domain.Instant(time.Now().UTC().UnixMilli() + skipped.Load()) }
`

// WHY: 本物の空きを測ると、空きの少ない Mac で通しの筋書きが全部止まる
const realSpace = `package worktree

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"strings"
)

func (g *git) FreeSpace(_ context.Context, dir string) (int64, error) {
	short, err := os.ReadFile(filepath.Join(filepath.Dir(filepath.Dir(dir)), "short-of-space"))
	if err == nil && strings.Contains(dir, string(short)) {
		return 1_500_000_000, nil
	}
	return math.MaxInt64, nil
}
`

// WHY: CI の待ち（2分）を実時間で待たず、本物の空きにも左右されないよう、-overlay で差し替える
func realOverlay(dir string) (string, error) {
	replace := map[string]string{}
	for original, body := range map[string]string{"../engine/infrastructure/clock/clock.go": realClock, "../engine/infrastructure/worktree/space.go": realSpace} {
		from, err := filepath.Abs(original)
		if err != nil {
			return "", err
		}
		replace[from] = filepath.Join(dir, filepath.Base(original))
		if err := os.WriteFile(replace[from], []byte(body), 0o600); err != nil {
			return "", err
		}
	}
	overlay, err := json.Marshal(map[string]map[string]string{"Replace": replace})
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "overlay.json")
	return path, os.WriteFile(path, overlay, 0o600)
}

// WHY: 組み立ては1回だけなので、筋書きの t.TempDir に置くと後の筋書きでは消えている
func realLoopctl(t *testing.T) string {
	t.Helper()
	realBuild.Do(func() {
		dir := filepath.Dir(mainFakes["fakeagent"])
		realBinary = filepath.Join(dir, realRunner)
		overlay, err := realOverlay(dir)
		if err != nil {
			realBuildFail = err
			return
		}
		out, err := exec.Command("go", "build", "-overlay", overlay, "-o", realBinary, "../../cmd/loopctl").CombinedOutput()
		if err != nil {
			realBuildFail = fmt.Errorf("loopctl を組み立てられない: %w\n%s", err, out)
		}
	})
	if realBuildFail != nil {
		t.Fatal(realBuildFail)
	}
	return realBinary
}

type realSystem struct {
	bin    string
	config string
}

func (realSystem) name() string { return "本物の loopctl" }

func (realSystem) has(c capability) bool { return c == capBoard }

func (s realSystem) command(w *world, args ...string) *exec.Cmd {
	cmd := exec.Command(s.bin, args...)
	cmd.Env, cmd.Dir = w.env, w.root
	return cmd
}

func (s realSystem) runner(w *world, resume bool) *exec.Cmd {
	args := []string{"runner", "--config", s.config, "--poll", "200ms"}
	if resume {
		args = append(args, "--resume")
	}
	if w.leaseMS != 0 {
		args = append(args, "--lease", strconv.FormatInt(w.leaseMS, 10)+"ms")
	}
	return s.command(w, args...)
}

func (s realSystem) instruct(w *world, lane, instruction string) {
	args := []string{"runner", "instruct", "--config", s.config}
	if lane != "" {
		args = append(args, "--lane", lane)
	}
	s.run(w, append(args, instruction)...)
}

func (s realSystem) answer(w *world, lane string, a result.Answer) {
	s.run(w, "answer", "--config", s.config, "--lane", lane, "--question", a.Question, "--choice", a.Choice, "--text", a.Text)
}

func (s realSystem) run(w *world, args ...string) {
	w.t.Helper()
	if out, err := s.command(w, args...).CombinedOutput(); err != nil {
		w.t.Fatalf("loopctl %v: %v\n%s", args, err, out)
	}
}

func (realSystem) recordPath(w *world) string {
	return filepath.Join(w.loop, "harness", "go-runner.jsonl")
}

func (realSystem) lanes(w *world) map[string]string {
	rec, _ := domain.FoldRecord(w.entries())
	out := map[string]string{}
	for _, name := range rec.Names() {
		out[name] = string(rec.Lane(name).State())
	}
	return out
}

func (s realSystem) screen(w *world) screenView {
	w.t.Helper()
	raw, err := s.command(w, "board", "--config", s.config, "--print").Output()
	if err != nil {
		w.t.Fatalf("loopctl board --print: %v", err)
	}
	var board boardview.Board
	if err := json.Unmarshal(raw, &board); err != nil {
		w.t.Fatal(err)
	}
	if len(board.Loops) != 1 || board.Loops[0].View == nil {
		w.t.Fatalf("画面のデータのループが %d つか、中身が無い", len(board.Loops))
	}
	return realScreen(*board.Loops[0].View)
}

// WHY: 条件・前提・指摘は直さず出すので、記号の確かめに混ぜると落ちる
func realScreen(view boardview.View) screenView {
	out := screenView{themes: map[string]screenTheme{}}
	turns := view.RoundTurns
	for _, t := range view.Themes {
		out.themes[t.Lane] = screenTheme{state: t.State, title: t.Title, turns: len(t.Turns)}
		turns = append(turns, t.Turns...)
		out.texts = append(out.texts, t.Title)
		if t.AbandonedWhy != nil {
			out.abandoned = append(out.abandoned, *t.AbandonedWhy)
		}
	}
	for _, turn := range turns {
		if q := turn.Question; q != nil {
			out.questions = append(out.questions, q.Title, q.Premise, q.Why)
			for _, c := range q.Choices {
				out.questions = append(out.questions, c.Name, c.Effect)
			}
		}
		if e := turn.Escalation; e != nil {
			out.texts = append(out.texts, e.Title, e.What, e.Retry)
		}
	}
	for _, d := range view.Deferred {
		out.texts = append(out.texts, d.Title, d.Reconsider)
	}
	for _, row := range view.Steps {
		out.texts = append(out.texts, row.Name)
	}
	if view.Runner.Why != nil {
		out.texts = append(out.texts, *view.Runner.Why)
	}
	return out
}

// WHY: HOME を差し替えないと、実行者の本物のプラグインの導入の記録が増える
//
//declscope:shared
func realWorld(t *testing.T, more ...string) *world {
	t.Helper()
	w := worldNew(t)
	home := filepath.Join(w.root, "home")
	config := append([]string{"repo: " + w.script.Repo, "reports-dir: " + w.loop,
		"requests-dir: " + filepath.Join(w.root, "requests"), "project-dir: " + w.project, "worktrees-dir: " + filepath.Join(w.root, "wt"),
		"worktree-prefix: loop-", "main-branch: main", "rounds: 1", "themes-per-round: 2", "second-opinion-command: codex",
		"second-opinion-fallback: none", "auto-merge: false", "discussion-issues: false",
		"harness:", "  areas: [src]", "  runner:", "    command: claude -p",
		"  follow:", "    fetch-seconds: 1", "    pull-seconds: 1"}, more...)
	if err := os.WriteFile(filepath.Join(w.root, "config.yaml"), []byte(strings.Join(config, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{home, filepath.Join(w.root, "requests"), filepath.Join(w.root, "wt")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	realCheckTable(w)
	w.env = append(w.env, "HOME="+home, "XDG_CONFIG_HOME="+home, "XDG_CACHE_HOME="+home)
	sys := realSystem{bin: realLoopctl(t), config: filepath.Join(w.root, "config.yaml")}
	w.sys = sys
	sys.run(w, "start", "--config", sys.config)
	t.Cleanup(func() {
		if t.Failed() {
			realDump(w)
		}
	})
	return w
}

func TestScenarioRealLoopctlFollowsThePullUntilMerged(t *testing.T) {
	t.Parallel()
	w := realWorld(t)
	runner := w.startRunner(false)
	w.until("PR が出て周が閉じる", realLimit, func() bool { return len(w.pullRequests()) == 1 && flowFinished(w)() })
	if code, done := w.exitCode(runner); done {
		t.Fatalf("PR が開いているのにランナーが終わった（%d）\n%s", code, w.tail())
	}
	for _, slice := range []string{"s1", "s2"} {
		lane := flowThemeLane + "/" + slice
		if n := w.count(domain.RunEnded, func(e domain.Entry) bool { return e.Lane() == lane && e.Decision() != domain.GatePass }); n != 0 {
			t.Fatalf("スライス %s の実装が %d 回通らなかった（宣言したファイルだけを触っていない）", slice, n)
		}
	}
	other := filepath.Join(w.root, "other")
	w.git(w.root, "clone", "-q", w.origin, other)
	w.git(other, "commit", "--allow-empty", "-q", "-m", "GitHub でほかの PR をマージした")
	w.git(other, "push", "-q", "origin", "HEAD:main")
	moved := w.git(other, "rev-parse", "HEAD")
	branch := w.pullRequests()[0].Head
	w.until("取り込みのレーンが GitHub の main を PR へ押し上げ、出し口が終わる", realLimit, func() bool {
		head, err := exec.Command("git", "-C", w.origin, "rev-parse", "refs/heads/"+branch).Output()
		published := w.count(domain.RunEnded, func(e domain.Entry) bool {
			return strings.HasPrefix(e.Lane(), flowThemeLane+"/main-") && strings.Contains(e.StepResult(), `"head":"`+strings.TrimSpace(string(head))+`"`)
		})
		return err == nil && published > 0 && exec.Command("git", "-C", w.origin, "merge-base", "--is-ancestor", moved, "refs/heads/"+branch).Run() == nil
	})
	if w.git(w.project, "rev-parse", "main") == moved {
		t.Fatal("手元の main を進めた")
	}
	body := w.pullRequests()[0].Body
	if problems := wrap.PullBodyProblems(body, 0, []string{"request-1"}, func(string) bool { return false }); len(problems) != 0 {
		t.Fatalf("出した PR の本文: %q\n%s", problems, body)
	}
	realMerge(w)
	if code := w.waitExit(runner, realLimit); code != 0 {
		t.Fatalf("PR がマージされた後のランナーの終わりが %d\n%s", code, w.tail())
	}
	if w.count(domain.RunEnded, func(e domain.Entry) bool { return strings.Contains(e.StepResult(), `"state":"merged"`) }) == 0 {
		t.Fatal("PR がマージされた状態が記録に無い")
	}
	if n := len(w.pullRequests()); n != 1 {
		t.Fatalf("PR が %d 本", n)
	}
	log, err := os.ReadFile(filepath.Join(w.loop, "harness", "go-runner", "runner.log"))
	if err != nil || !strings.Contains(string(log), "事前点検で空打ちした") || strings.Contains(string(log), "前に断られた操作") {
		t.Fatalf("事前点検の控えが無いか、断りでない文が並んだ: %v\n%s", err, log)
	}
}

func TestScenarioRealLoopctlFixesAFailingCI(t *testing.T) {
	t.Parallel()
	w := realWorld(t)
	w.script.CIFail = 1
	w.saveScript()
	w.startRunner(false)
	w.until("CI を直して周が閉じる", realLimit, flowFinished(w))
	var ends []domain.GateDecision
	for _, e := range w.entries() {
		if e.Kind() == domain.RunEnded && e.Lane() == flowThemeLane && e.Run().Step() == domain.StepPublish {
			ends = append(ends, e.Decision())
		}
	}
	if !slices.Equal(ends, []domain.GateDecision{domain.GateBack, domain.GatePass}) {
		t.Fatalf("PR の公開の終わり %v\n%s", ends, w.tail())
	}
	fix := false
	for _, b := range w.briefs(domain.StepImplement) {
		fix = fix || strings.Contains(b, "CI の落ちの直し") && strings.Contains(b, "読み直す")
	}
	if !fix || len(w.pullRequests()) != 1 {
		t.Fatalf("直しの依頼文に落ちたテストが無いか、PR が %d 本", len(w.pullRequests()))
	}
}

func TestScenarioRealEmptyInboxAsksForCandidatesAndTheThemeMovesOn(t *testing.T) {
	t.Parallel()
	w := realWorld(t)
	runner := w.startRunner(false)
	w.until("採ったテーマの設計が通る", realLimit, func() bool { return w.passed(flowThemeLane, domain.StepDesign) != nil })
	briefs := w.briefs(domain.StepIntake)
	if len(briefs) == 0 || !strings.Contains(briefs[0], "この周に足す要求: 候補の洗い出し") || !strings.Contains(briefs[0], "候補を探す範囲: src") {
		t.Fatalf("要求の採否の依頼文が候補の洗い出しを求めていない: %v", briefs)
	}
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d\n%s", code, w.tail())
	}
}

func TestScenarioRealTwoResumesStartOneRunner(t *testing.T) {
	t.Parallel()
	w := realWorld(t)
	held := func() bool { return oslock.Held(oslock.RunnerLock(filepath.Join(w.loop, "harness"))) }
	booted := func() int {
		return w.count(domain.Booted, func(e domain.Entry) bool { return !e.Resume() })
	}
	runner := w.startRunner(false)
	w.until("ランナーが起きる", realLimit, func() bool { return held() && booted() == 1 })
	w.crashRunner(runner)
	stop := func() {
		if held() {
			w.sys.instruct(w, "", "halt")
			w.until("再開したランナーが止まる", realLimit, func() bool { return !held() })
		}
	}
	t.Cleanup(stop)
	var both errgroup.Group
	both.SetLimit(2)
	for i := 0; i < 2; i++ {
		both.Go(func() error {
			cmd := exec.Command(realBinary, "runner", "resume", "--config", filepath.Join(w.root, "config.yaml"))
			cmd.Env, cmd.Dir = w.env, w.root
			if out, err := cmd.CombinedOutput(); err != nil {
				return fmt.Errorf("再開できない: %w\n%s", err, out)
			}
			return nil
		})
	}
	if err := both.Wait(); err != nil {
		t.Fatal(err)
	}
	w.until("再開したランナーが記録に起動を書く", realLimit, func() bool { return booted() >= 2 })
	if !held() {
		t.Fatal("再開を頼んだコマンドが終わると、ランナーも終わった")
	}
	stop()
	if n := booted(); n != 2 {
		t.Fatalf("再開を同時に2つ送ると、ランナーが %d つ起きた", n-1)
	}
}

func realCheckTable(w *world) {
	table := `{"version": 1, "base_default": "main", "groups": [{"id": "ALL", "label": "全部", "globs": ["**"]}],` +
		` "checks": [{"id": "C1", "label": "偽の検査", "commands": [{"cwd": ".", "argv": ["check"]}]}], "table": {"ALL": ["C1"]}, "triggers": {}}` + "\n"
	path := filepath.Join(w.project, "tools", "check-plan.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(table), 0o600); err != nil {
		w.t.Fatal(err)
	}
	w.git(w.project, "add", "-A")
	w.git(w.project, "commit", "-q", "-m", "検査の表")
	w.git(w.project, "push", "-q", "origin", "HEAD:main")
}

func realDump(w *world) {
	lanes := filepath.Join(w.loop, "harness", "go-runner", "lanes")
	_ = filepath.Walk(lanes, func(path string, info os.FileInfo, err error) error { // WHY: 落ちた後の手がかりを出すだけで、歩けなくても結果は変わらない
		if err != nil || info.IsDir() {
			return nil
		}
		raw, _ := os.ReadFile(path) // WHY: 読めなければ空で出す
		text := string(raw)
		w.t.Logf("== %s\n%s", strings.TrimPrefix(path, lanes), text[max(0, len(text)-1500):])
		return nil
	})
}

func realMerge(w *world) {
	g, err := script.LoadGitHub(w.script.Scratch)
	if err != nil {
		w.t.Fatal(err)
	}
	for i := range g.PullRequests {
		g.PullRequests[i].State = "MERGED"
	}
	raw, err := json.Marshal(g)
	if err != nil {
		w.t.Fatal(err)
	}
	if err := script.Replace(filepath.Join(w.script.Scratch, script.GitHubFile), raw); err != nil {
		w.t.Fatal(err)
	}
	w.t.Log("PR をマージした: " + strconv.Itoa(len(g.PullRequests)) + " 本")
}
