package preflight

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"
	"unicode"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/domain"
)

const (
	preflightTimeout = time.Minute
	preflightRemote  = "origin"
	preflightBlocked = 2
	preflightOutput  = 300
)

// WHY: hooks.json の Bash の組と揃えないと、エージェントでは断られる操作が空打ちで通る
var preflightBashHooks = []string{"pr-permission", "property-guard"}

// WHY: git の失敗の文は引数を並べるので、コミットの文も言語の組にしないと英語の文に日本語が混じる
var preflightCommitMessage = message.New("事前点検の空打ち", "preflight dry run")

type Facts struct {
	ProjectDir   string
	WorktreesDir string
	PushBranch   string
	Env          map[string]string
	Deny         []string
	Language     message.Language
}

type preflight struct {
	self  string
	env   []string
	facts Facts
}

// WHY: env をエージェントに渡す物と違えると、空打ちが通っても本番で断られる
func NewPreflight(facts Facts, self string, env []string) application.PreflightPort {
	return &preflight{self: self, env: env, facts: facts}
}

func (p *preflight) Try(ctx context.Context, op domain.PreflightOperation) error {
	facts := p.facts
	ctx, cancel := context.WithTimeout(ctx, preflightTimeout)
	defer cancel()
	switch op.Kind() {
	case domain.PreflightWrite:
		return preflightWrite(facts.WorktreesDir)
	case domain.PreflightCommit:
		return p.commit(ctx, facts)
	case domain.PreflightPush:
		return p.run(ctx, facts.ProjectDir, "git", "push", "--dry-run", "--no-verify", preflightRemote, "HEAD:refs/heads/"+facts.PushBranch)
	case domain.PreflightAuth:
		return p.run(ctx, facts.ProjectDir, "gh", "auth", "status")
	}
	return p.guard(ctx, facts, op)
}

func preflightWrite(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return message.Errorf("worktree を置くフォルダを作れない: %w", "Cannot create the folder for worktrees: %w", err)
	}
	f, err := os.CreateTemp(dir, ".loop-preflight-*")
	if err != nil {
		return message.Errorf("worktree を置くフォルダに書けない: %w", "Cannot write to the folder for worktrees: %w", err)
	}
	defer func() {
		_ = os.Remove(f.Name()) // WHY: 消せなくても点検の結果は書けたかで決まる。残った一時のファイルは worktree の外
	}()
	defer func() {
		_ = f.Close() // WHY: 書けたかは Write と Sync で確かめた
	}()
	if _, err := f.WriteString("事前点検の空打ち\n"); err != nil {
		return message.Errorf("worktree を置くフォルダに書けない: %w", "Cannot write to the folder for worktrees: %w", err)
	}
	if err := f.Sync(); err != nil {
		return message.Errorf("worktree を置くフォルダに書いた物を残せない: %w", "Cannot keep what was written in the folder for worktrees: %w", err)
	}
	return nil
}

// WHY: 本物のブランチと作業ツリーを動かさないよう、detach した一時の worktree でコミットする
func (p *preflight) commit(ctx context.Context, facts Facts) error {
	if err := os.MkdirAll(facts.WorktreesDir, 0o700); err != nil {
		return message.Errorf("worktree を置くフォルダを作れない: %w", "Cannot create the folder for worktrees: %w", err)
	}
	dir, err := os.MkdirTemp(facts.WorktreesDir, ".loop-preflight-commit-*")
	if err != nil {
		return message.Errorf("一時の worktree の場所を作れない: %w", "Cannot create a temporary worktree location: %w", err)
	}
	defer func() {
		_ = p.run(context.WithoutCancel(ctx), facts.ProjectDir, "git", "worktree", "remove", "--force", dir) // WHY: 外せなくても下で消して prune する
		_ = os.RemoveAll(dir)                                                                                // WHY: 残っても worktree の外の隠れた一時の場所
		_ = p.run(context.WithoutCancel(ctx), facts.ProjectDir, "git", "worktree", "prune")                  // WHY: 消した worktree の記録を本体の .git から外す。失敗しても次の prune で外れる
	}()
	if err := p.run(ctx, facts.ProjectDir, "git", "worktree", "add", "--no-checkout", "--detach", dir, "HEAD"); err != nil {
		return err
	}
	if err := p.run(ctx, dir, "git", "read-tree", "HEAD"); err != nil {
		return err
	}
	return p.run(ctx, dir, "git", "commit", "--allow-empty", "--no-verify", "-q", "-m", preflightCommitMessage.In(message.Japanese))
}

// WHY: 前に断られた操作（rm など）が渡るので、コマンドそのものは走らせない
func (p *preflight) guard(ctx context.Context, facts Facts, op domain.PreflightOperation) error {
	for _, rule := range facts.Deny {
		if domain.PreflightDenyMatches(rule, op) {
			return message.Errorf("permissions.deny の %s に当たる", "matches the permissions.deny rule %s", rule)
		}
	}
	if op.Tool() != "Bash" {
		return nil
	}
	payload, err := json.Marshal(map[string]any{"hook_event_name": "PreToolUse", "session_id": "preflight", "cwd": facts.ProjectDir,
		"tool_name": op.Tool(), "tool_input": map[string]string{"command": op.Input()}})
	if err != nil {
		return message.Errorf("フックへの入力を作れない: %w", "Cannot build the hook input: %w", err)
	}
	env := append([]string(nil), p.env...)
	for k, v := range facts.Env {
		env = append(env, k+"="+v)
	}
	for _, hook := range preflightBashHooks {
		if err := p.hook(ctx, facts.ProjectDir, env, hook, payload); err != nil {
			return err
		}
	}
	return nil
}

func (p *preflight) hook(ctx context.Context, dir string, env []string, hook string, payload []byte) error {
	cmd := bounded.GroupCommand(ctx, p.self, "hook", hook)
	cmd.Dir, cmd.Env, cmd.Stdin = dir, env, bytes.NewReader(payload)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit) && exit.ExitCode() == preflightBlocked:
		return p.refused(message.Errorf("フック %s が止めた: %s", "Hook %s stopped it: %s", hook, preflightHead(stderr.String())), hook, stderr.String())
	case err != nil && !errors.As(err, &exit):
		return message.Errorf("フック %s を起こせない: %w", "Cannot run hook %s: %w", hook, err)
	}
	var out struct {
		Hook struct {
			Decision string `json:"permissionDecision"`
			Reason   string `json:"permissionDecisionReason"`
		} `json:"hookSpecificOutput"`
	}
	if json.Unmarshal(stdout.Bytes(), &out) == nil && out.Hook.Decision == "deny" {
		return p.refused(message.Errorf("フック %s が断った: %s", "Hook %s refused it: %s", hook, preflightHead(out.Hook.Reason)), hook, out.Hook.Reason)
	}
	return nil
}

// WHY: フックの理由はエージェント向けの日本語で返るので、英語のループではそのまま差し込めない
func (p *preflight) refused(whole error, hook, reason string) error {
	japanese := func(r rune) bool { return unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Han) }
	if p.facts.Language != message.English || !strings.ContainsFunc(preflightHead(reason), japanese) {
		return whole
	}
	return message.Errorf("フック %s が断った（理由はエージェント向けの日本語）",
		"Hook %s refused it. It words the reason for agents in Japanese only; try the operation in an agent session to read it", hook)
}

func (p *preflight) run(ctx context.Context, dir, name string, args ...string) error {
	cmd := bounded.GroupCommand(ctx, name, args...)
	cmd.Dir, cmd.Env = dir, p.env
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		return message.Errorf("%s %s が終了コード %d で終わった: %s", "%s %s exited with code %d: %s",
			name, preflightArgs(args), exit.ExitCode(), preflightHead(string(out)))
	case err != nil:
		return message.Errorf("%s を起こせない: %w", "Cannot run %s: %w", name, err)
	}
	return nil
}

func preflightArgs(args []string) message.Text {
	line := strings.Join(args, " ")
	if before, found := strings.CutSuffix(line, preflightCommitMessage.In(message.Japanese)); found {
		return message.New("%s%s", "%s%s", before, preflightCommitMessage)
	}
	return message.New("%s", "%s", line)
}

func preflightHead(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if r := []rune(text); len(r) > preflightOutput {
		return string(r[:preflightOutput]) + "…"
	}
	return text
}
