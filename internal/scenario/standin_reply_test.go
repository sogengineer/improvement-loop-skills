//go:build unix

//declscope:namespace standin

package scenario

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/stepfile"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func standinStream(text string) (string, *stepfile.OutcomeUsage) {
	reply := text
	var usage *stepfile.OutcomeUsage
	scanner := bufio.NewScanner(strings.NewReader(text))
	scanner.Buffer(make([]byte, 0, 1<<16), 1<<22)
	for scanner.Scan() {
		var line struct {
			Type   string `json:"type"`
			Result string `json:"result"`
			Usage  *struct {
				Input  int64 `json:"input_tokens"`
				Output int64 `json:"output_tokens"`
				Cache  int64 `json:"cache_read_input_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal(scanner.Bytes(), &line) != nil || line.Type != "result" {
			continue
		}
		reply = line.Result
		if line.Usage != nil {
			usage = &stepfile.OutcomeUsage{Input: line.Usage.Input, Output: line.Usage.Output, Cache: line.Usage.Cache}
		}
	}
	return reply, usage
}

var standinSymbol = regexp.MustCompile("[`/]|\\.[a-z]{1,4}\\b|\\b[0-9a-f]{7,40}\\b")

func standinCheckReply(id domain.StepID, reply string) (*result.Step, []string) {
	_, body, ok := strings.Cut(reply, "```loop-result")
	if !ok {
		return nil, []string{"返答に loop-result の囲みが無い"}
	}
	body, _, _ = strings.Cut(body, "```")
	var r result.Step
	if err := json.Unmarshal([]byte(body), &r); err != nil {
		return nil, []string{"返答の囲みが JSON でない"}
	}
	filled := map[domain.StepID]bool{domain.StepIntake: r.Intake != nil, domain.StepDesign: r.Design != nil,
		domain.StepImplement: r.Implement != nil, domain.StepReview: r.Review != nil, domain.StepAccept: r.Accept != nil, domain.StepRetro: r.Retro != nil}
	if !filled[id] {
		return nil, []string{"返答にステップの欄 " + string(id) + " が無い"}
	}
	var refusal []string
	for _, q := range r.Questions {
		for _, text := range []string{q.Title, q.Premise, q.Why} {
			if standinSymbol.MatchString(text) {
				refusal = append(refusal, "問いの文に記号・パス・ハッシュがある: "+q.ID)
			}
		}
	}
	return &r, refusal
}

func standinPublish(order stepfile.Order, o stepfile.Outcome) stepfile.Outcome {
	o.UsageMissing = "エージェントを起こしていない"
	branch := "feature/" + order.Theme
	if order.Slice == standinMainLane {
		if _, err := standinGit(order.Cwd, "fetch", "-q", "origin"); err == nil {
			_, _ = standinGit(order.Cwd, "merge", "-q", "--no-edit", "origin/main") // WHY: ぶつかれば下の push の先頭で分かる
		}
	}
	head, err := standinGit(order.Cwd, "rev-parse", "HEAD")
	if err != nil {
		o.Reason = string(domain.NoReply)
		return o
	}
	number := standinOpenPR(branch)
	remote, _ := standinGit(order.Cwd, "ls-remote", "origin", "refs/heads/"+branch) // WHY: 無ければ空で、まだ push していない
	refused := ""
	if number == 0 || !strings.HasPrefix(remote, head) {
		body := filepath.Join(order.Loop, "replies", strconv.FormatInt(order.Token, 10)+".body.md")
		if err := os.MkdirAll(filepath.Dir(body), 0o700); err == nil {
			_ = os.WriteFile(body, []byte("PR の本文\n"), 0o600) // WHY: 書けなければ出し口が断り、断りの文で分かる
		}
		cmd := standinDetached("publish", order.Cwd, "main", "保存を速くする", body)
		if out, err := cmd.CombinedOutput(); err != nil {
			refused = strings.TrimSpace(string(out))
		}
		number = standinOpenPR(branch)
	}
	mainHead, _ := standinGit(order.Cwd, "rev-parse", "origin/main") // WHY: 読めなければ空で返し、公開の結果は捨てない
	tree, _ := standinGit(order.Cwd, "rev-parse", "HEAD^{tree}")     // WHY: 替え玉の通過判定は木を見ないので、読めなければ空でよい
	o.Reason = string(domain.ReplyRecorded)
	o.StepResult = &result.Step{Publish: &result.Publish{Number: number, State: "draft", Head: head, MainHead: mainHead, Tree: tree, Refused: refused}}
	return o
}

func standinOpenPR(branch string) int {
	out, err := standinDetached("gh", "pr", "list", "--head", branch, "--json", "number").Output()
	if err != nil {
		return 0
	}
	var prs []struct {
		Number int `json:"number"`
	}
	if json.Unmarshal(out, &prs) != nil || len(prs) == 0 {
		return 0
	}
	return prs[0].Number
}

// WHY: 包みと同じ組で起こすと、包みの組を止めるときに出し口まで止まり、PR の公開が途中で切れる
func standinDetached(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd
}
