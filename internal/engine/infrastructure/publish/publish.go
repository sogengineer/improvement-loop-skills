//declscope:core

// WHY: push と PR の作成を直に書くと push 先の限定と draft の固定が外れるので、スクリプトを呼ぶ
package publish

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/check"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
)

const scriptRefusedExit = 3

//go:embed publish.sh
var bundled string

type publisher struct {
	gh       string
	script   string
	worktree string
	base     string
	env      []string
}

func NewPublisher(gh, script, worktree, base string, env []string) wrap.PublishPort {
	return &publisher{gh: gh, script: script, worktree: worktree, base: base, env: env}
}

type pullRow struct {
	Number int    `json:"number"`
	State  string `json:"state"`
	Draft  bool   `json:"isDraft"`
	Head   string `json:"headRefOid"`
}

func (p *publisher) Pull(ctx context.Context, branch string) (int, string, string, error) {
	out, err := p.ask(ctx, "pr", "list", "--head", branch, "--state", "all", "--json", "number,state,isDraft,headRefOid")
	if err != nil {
		return 0, "", "", message.Errorf("PR の一覧を聞けない: %w", "Cannot list the pull requests: %w", err)
	}
	var rows []pullRow
	if err := json.Unmarshal(out, &rows); err != nil {
		return 0, "", "", message.Errorf("PR の一覧を読めない: %w", "Cannot read the list of pull requests: %w", err)
	}
	var pick *pullRow
	for i := range rows {
		r := &rows[i]
		if pick == nil || (r.State == "OPEN" && pick.State != "OPEN") || (r.State == pick.State && r.Number > pick.Number) {
			pick = r
		}
	}
	if pick == nil {
		return 0, "", "", nil
	}
	return pick.Number, stateOf(*pick), pick.Head, nil
}

func stateOf(r pullRow) string {
	switch strings.ToUpper(r.State) {
	case "OPEN":
		if r.Draft {
			return "draft"
		}
		return "open"
	case "MERGED":
		return "merged"
	}
	return "closed"
}

type checkRunsPage struct {
	CheckRuns []checkRunRow `json:"check_runs"`
}

type checkRunRow struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	App        struct {
		Slug string `json:"slug"`
	} `json:"app"`
	Suite struct {
		ID int64 `json:"id"`
	} `json:"check_suite"`
}

type statusPage struct {
	Statuses []struct {
		Context string `json:"context"`
		State   string `json:"state"`
	} `json:"statuses"`
}

type runsPage struct {
	Runs []runRow `json:"workflow_runs"`
}

type runRow struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	Attempt    int    `json:"run_attempt"`
	Workflow   int64  `json:"workflow_id"`
	Suite      int64  `json:"check_suite_id"`
}

const (
	completed  = "completed"
	ciAPI      = "repos/{owner}/{repo}/"
	ciPageSize = "per_page=100"
)

// WHY: gh pr view の一覧は PR の先頭の反映が遅れうるので、コミットを名指す gh api に聞く
func (p *publisher) CI(ctx context.Context, sha string) (shape.CIState, error) {
	var checks []checkRunRow
	var statuses []shape.CICheck
	var runs []runRow
	err := pages(ctx, p, ciAPI+"commits/"+sha+"/check-runs?"+ciPageSize, func(page checkRunsPage) { checks = append(checks, page.CheckRuns...) })
	if err == nil {
		err = pages(ctx, p, ciAPI+"commits/"+sha+"/status?"+ciPageSize, func(page statusPage) {
			for _, s := range page.Statuses {
				done := s.State != "pending"
				statuses = append(statuses, shape.CICheck{Name: s.Context, Done: done, Failed: done && s.State != "success"})
			}
		})
	}
	if err == nil {
		err = pages(ctx, p, ciAPI+"actions/runs?head_sha="+sha+"&"+ciPageSize, func(page runsPage) { runs = append(runs, page.Runs...) })
	}
	return ciState(checks, statuses, runs), err
}

// WHY: 同じ workflow の後の run がある取り消しは置き換わった物なので、その検査ごと落とす
func ciState(checks []checkRunRow, statuses []shape.CICheck, runs []runRow) (out shape.CIState) {
	latest := map[int64]int64{}
	for _, r := range runs {
		latest[r.Workflow] = max(latest[r.Workflow], r.ID)
	}
	replaced := map[int64]bool{}
	for _, r := range runs {
		if r.Conclusion == "cancelled" && r.ID < latest[r.Workflow] {
			replaced[r.Suite] = true
			continue
		}
		out.Runs = append(out.Runs, shape.CIRun{ID: r.ID, Name: r.Name, Done: r.Status == completed,
			Failed: r.Status == completed && !passed(r.Conclusion), Attempt: r.Attempt})
	}
	for _, c := range checks {
		if replaced[c.Suite.ID] {
			continue
		}
		check := shape.CICheck{Name: c.Name, Done: c.Status == completed, Failed: c.Status == completed && !passed(c.Conclusion)}
		if c.App.Slug == "github-actions" {
			check.Job = c.ID
		}
		out.Checks = append(out.Checks, check)
	}
	out.Checks = append(out.Checks, statuses...)
	return out
}

func passed(conclusion string) bool {
	return conclusion == "success" || conclusion == "neutral" || conclusion == "skipped"
}

// WHY: gh api --paginate は、ページごとの JSON を続けて書く
func pages[T any](ctx context.Context, p *publisher, path string, each func(T)) error {
	raw, err := p.ask(ctx, "api", "--paginate", path)
	if err != nil {
		return err
	}
	for dec := json.NewDecoder(bytes.NewReader(raw)); dec.More(); {
		var page T
		if err := dec.Decode(&page); err != nil {
			return message.Errorf("gh の返り %s を読めない: %w", "Cannot read the gh output of %s: %w", path, err)
		}
		each(page)
	}
	return nil
}

func (p *publisher) ask(ctx context.Context, args ...string) ([]byte, error) {
	cmd := bounded.Command(ctx, p.gh, args...)
	cmd.Dir, cmd.Env = p.worktree, p.env
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		return nil, message.Errorf("gh %s が落ちた: %w: %s", "gh %s failed: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(errOut.String()))
	}
	return out.Bytes(), nil
}

func (p *publisher) Rerun(ctx context.Context, run int64) error {
	_, err := p.ask(ctx, "run", "rerun", strconv.FormatInt(run, 10), "--failed")
	return err
}

func (p *publisher) FailedLog(ctx context.Context, job int64) (string, error) {
	raw, err := p.ask(ctx, "run", "view", "--job", strconv.FormatInt(job, 10), "--log-failed")
	if err != nil {
		return "", err
	}
	return check.Excerpt(string(raw)), nil
}

// WHY: 出し口は前提の不成立を終了コード3で返すので、ほかの失敗と分けて断りにする
func (p *publisher) Publish(ctx context.Context, branch, title, body string, existingOnly bool) (int, error) {
	dir, err := os.MkdirTemp("", "loopctl-pr-")
	if err != nil {
		return 0, message.Errorf("本文の置き場を作れない: %w", "Cannot create a folder for the body: %w", err)
	}
	defer func() {
		_ = os.RemoveAll(dir) // WHY: 一時の置き場の掃除。消せなくても公開の結果は変わらない
	}()
	file := filepath.Join(dir, "body.md")
	if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
		return 0, message.Errorf("本文を書けない: %w", "Cannot write the body: %w", err)
	}
	args := []string{p.script, p.worktree, p.base, title, file}
	if p.script == "" {
		args = append([]string{"-c", bundled, "publish.sh"}, args[1:]...)
	}
	cmd := bounded.Command(ctx, "bash", args...)
	cmd.Dir, cmd.Env = p.worktree, p.env
	if existingOnly {
		cmd.Env = append(cmd.Environ(), "PUBLISH_EXISTING_ONLY=1")
	}
	var errOut bytes.Buffer
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == scriptRefusedExit {
			return 0, &wrap.RefusedError{Text: strings.TrimSpace(errOut.String())}
		}
		return 0, message.Errorf("出し口が失敗した: %w: %s", "The publish command failed: %w: %s", err, strings.TrimSpace(errOut.String()))
	}
	number, _, _, err := p.Pull(ctx, branch)
	if err != nil {
		return 0, err
	}
	if number == 0 {
		return 0, message.Errorf("公開の後も PR が見つからない", "No pull request was found after publishing")
	}
	return number, nil
}
