//go:build unix

//declscope:namespace standin

package scenario

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/stepfile"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/scenario/script"
)

//declscope:shared
func standinStepMain() int {
	if len(os.Args) < 3 || os.Args[1] != "--order" {
		standinWarn("包みの引数は --order <入力のファイル>")
		return 1
	}
	raw, err := os.ReadFile(os.Args[2])
	if err != nil {
		standinWarn(err)
		return 1
	}
	order, err := stepfile.DecodeOrder(raw)
	if err != nil {
		standinWarn(err)
		return 0
	}
	o := stepfile.Outcome{Lane: order.Lane, Token: order.Token, Step: order.Step, Model: order.Model}
	if err := standinPrepare(order); err != nil {
		standinWarn(err)
		o.Reason, o.UsageMissing = string(domain.NoReply), "用意で落ちた"
	} else {
		o = standinWork(order, o)
	}
	out, err := stepfile.EncodeOutcome(o)
	if err != nil {
		standinWarn(err)
		return 1
	}
	if err := script.Replace(order.ResultPath, out); err != nil {
		standinWarn(err)
		return 1
	}
	return 0
}

func standinPrepare(order stepfile.Order) error {
	if order.Theme == "" {
		return nil
	}
	if _, err := os.Stat(order.Cwd); err == nil {
		return nil
	}
	if _, err := standinGit(order.Project, "fetch", "-q", "origin"); err != nil {
		return err
	}
	_, err := standinGit(order.Project, "worktree", "add", "-q", "-B", "feature/"+order.Theme, order.Cwd, "origin/main")
	return err
}

func standinGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %v: %w: %s", args, err, out)
	}
	return strings.TrimSpace(string(out)), nil
}

func standinWork(order stepfile.Order, o stepfile.Outcome) stepfile.Outcome {
	s, err := script.Load(os.Getenv(script.Env))
	if err != nil {
		o.Reason, o.UsageMissing = string(domain.NoReply), err.Error()
		return o
	}
	switch domain.StepID(order.Step) {
	case domain.StepCheck:
		return standinCheck(order, o, s)
	case domain.StepPublish:
		return standinPublish(order, o)
	}
	return standinAgent(order, o)
}

func standinCheck(order stepfile.Order, o stepfile.Outcome, s script.Script) stepfile.Outcome {
	o.UsageMissing = "エージェントを起こしていない"
	if s.Behavior("", order.Step, order.Lane, order.Attempt) == script.DoCrash {
		_ = syscall.Kill(os.Getpid(), syscall.SIGKILL) // WHY: 自分の pid への SIGKILL は失敗しないので、誤りは見ない
	}
	tree, err := standinGit(order.Cwd, "rev-parse", "HEAD^{tree}")
	if err != nil {
		o.Reason = string(domain.NoReply)
		return o
	}
	o.Reason = string(domain.ReplyRecorded)
	o.Checks = []stepfile.OutcomeCheck{{Check: "fast", Tree: tree, Passed: true}}
	o.StepResult = &result.Step{Check: &result.Check{Tree: tree, Passed: true}}
	return o
}

func standinBrief(order stepfile.Order, replyPath string) string {
	brief := ""
	for _, kv := range [][2]string{{script.KeyStep, order.Step}, {script.KeyRound, strconv.Itoa(order.Round)}, {script.KeyTheme, order.Theme},
		{script.KeySlice, order.Slice}, {script.KeyAttempt, strconv.Itoa(order.Attempt)}, {script.KeyReplyPath, replyPath}} {
		brief += kv[0] + ": " + kv[1] + "\n"
	}
	entries, err := standinEntries(order.Loop)
	if err != nil {
		return brief
	}
	var answers []string
	var redo string
	for _, e := range entries {
		if e.Lane() != order.Lane {
			continue
		}
		switch {
		case e.Kind() == domain.Answered:
			answers = append(answers, e.Answer())
		case e.Kind() == domain.RunEnded && e.Outcome() == domain.Progressed:
			answers, redo = nil, ""
		case e.Kind() == domain.RunEnded && e.Outcome() == domain.Reaped:
			redo = e.Note()
		}
	}
	if len(answers) > 0 {
		brief += "\n## 人の答え\n" + strings.Join(answers, "\n") + "\n"
	}
	if redo != "" {
		brief += "\n## やり直しの理由\n" + redo + "\n断られた操作は使わず、別の道でやり直す\n"
	}
	return brief
}

func standinAgent(order stepfile.Order, o stepfile.Outcome) stepfile.Outcome {
	replyPath := filepath.Join(order.Loop, "replies", strconv.FormatInt(order.Token, 10)+".md")
	name, args := "claude", []string{"-p", "--model", order.Model, "--output-format", "stream-json", "--verbose"}
	if order.Seat == "independent" {
		name, args = "codex", []string{"exec", "--sandbox", "read-only"}
	}
	cmd := exec.Command(name, args...)
	cmd.Dir = order.Cwd
	cmd.Stdin = strings.NewReader(standinBrief(order, replyPath))
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	runErr := cmd.Run()
	text := out.String()
	if runErr != nil {
		return standinFailure(o, text)
	}
	reply, usage := standinStream(text)
	o.Usage = usage
	if usage == nil {
		o.UsageMissing = "トークンを出さない席"
	}
	r, refusal := standinCheckReply(domain.StepID(order.Step), reply)
	if len(refusal) > 0 {
		o.Reason, o.Refusal = string(domain.ReplyRefused), refusal
		return o
	}
	if r.Implement != nil {
		standinFacts(order.Cwd, r.Implement)
	}
	o.Reason, o.StepResult = string(domain.ReplyRecorded), r
	return o
}

func standinFailure(o stepfile.Outcome, text string) stepfile.Outcome {
	o.UsageMissing = "返答なく終わった"
	switch {
	case strings.Contains(text, "usage limit reached"):
		o.Reason = string(domain.UsageLimit)
	case strings.Contains(text, "ECONNREFUSED"):
		o.Reason = string(domain.ProviderDown)
	case strings.Contains(text, "permission denied: "):
		o.Reason = string(domain.PermissionDenied)
		_, denied, _ := strings.Cut(text, "permission denied: ")
		o.Denied = []string{strings.TrimSpace(strings.SplitN(denied, "\n", 2)[0])}
	default:
		o.Reason = string(domain.NoReply)
	}
	return o
}

// WHY: 替え玉はテーマのブランチに直に書くので、取り込みは済んだ扱いにする
func standinFacts(cwd string, im *result.Implement) {
	base, err := standinGit(cwd, "merge-base", "HEAD", "origin/main")
	if err != nil {
		return
	}
	if commits, err := standinGit(cwd, "rev-list", base+"..HEAD"); err == nil {
		im.Commits = strings.Fields(commits)
	}
	if files, err := standinGit(cwd, "diff", "--name-only", base, "HEAD"); err == nil {
		im.Files = strings.Fields(files)
	}
	im.Merged = true
}
