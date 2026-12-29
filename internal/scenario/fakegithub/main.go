//go:build unix

//declscope:core

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/sogengineer/improvement-loop-skills/internal/scenario/script"
)

const (
	exitFailed   = 1
	exitMismatch = 3
	stateOpen    = "OPEN"
)

func main() {
	s, err := script.Load(os.Getenv(script.Env))
	if err != nil {
		warn(err)
		os.Exit(exitFailed)
	}
	if filepath.Base(os.Args[0]) == "gh" {
		os.Exit(gh(s, os.Args[1:]))
	}
	os.Exit(publish(s, os.Args[1:]))
}

func gh(s script.Script, argv []string) int {
	if len(argv) >= 2 && argv[0] == "auth" && argv[1] == "status" {
		if s.GitHubAuth == "fail" {
			warn("You are not logged into any GitHub hosts. To log in, run: gh auth login")
			return exitFailed
		}
		say("github.com\n  Logged in to github.com account fake")
		return 0
	}
	if slices.Equal(argv, []string{"repo", "view", "https://github.com/" + s.Repo, "--json", "nameWithOwner,defaultBranchRef,description,viewerPermission"}) {
		return printJSON(map[string]any{"nameWithOwner": s.Repo, "defaultBranchRef": map[string]string{"name": "main"},
			"description": "", "viewerPermission": "ADMIN"})
	}
	state, err := script.LoadGitHub(s.Scratch)
	if err != nil {
		warn(err)
		return exitFailed
	}
	switch {
	case len(argv) >= 2 && argv[0] == "pr" && argv[1] == "list":
		head, all := flagValue(argv, "--head"), flagValue(argv, "--state") == "all"
		found := []script.PullRequest{}
		for _, pr := range state.PullRequests {
			if pr.Head == head && (all || pr.State == stateOpen) {
				pr.OID = originHead(head)
				found = append(found, pr)
			}
		}
		if flagValue(argv, "-q") == "" {
			return printJSON(found)
		}
		if len(found) > 0 {
			say(fmt.Sprintf("%s\t%t\t%s", found[0].URL, found[0].Draft, found[0].Base))
		}
		return 0
	case len(argv) >= 2 && argv[0] == "pr" && argv[1] == "create":
		return create(s, argv)
	case len(argv) >= 3 && argv[0] == "pr" && argv[1] == "view":
		number, err := strconv.Atoi(argv[2])
		if err != nil {
			warn("PR の番号でない:", argv[2])
			return exitFailed
		}
		for _, pr := range state.PullRequests {
			if pr.Number == number {
				return printJSON(pr)
			}
		}
		warn(fmt.Sprintf("no pull requests found: %d\n", number))
		return exitFailed
	case len(argv) == 3 && argv[0] == "api":
		return api(s, argv[2])
	case len(argv) >= 2 && argv[0] == "run" && argv[1] == "view":
		say("check\tstep\t2026-01-02T03:04:05.1Z FAIL src/save.test.ts > 読み直す")
		return 0
	}
	warn(fmt.Sprintf("偽の gh が知らない呼び方: %v\n", argv))
	return exitFailed
}

// WHY: 本物は push していないブランチと、開いた PR のあるブランチを断るので、同じに断らないと順の誤りが通る
func create(s script.Script, argv []string) int {
	unlock, err := lockState(s.Scratch)
	if err != nil {
		warn(err)
		return exitFailed
	}
	defer unlock()
	state, err := script.LoadGitHub(s.Scratch)
	if err != nil {
		warn(err)
		return exitFailed
	}
	head := flagValue(argv, "--head")
	taken := slices.ContainsFunc(state.PullRequests, func(pr script.PullRequest) bool { return pr.Head == head && pr.State == stateOpen })
	if taken || originHead(head) == "" {
		warn("pull request create failed:", head)
		return exitFailed
	}
	return open(s, state, script.PullRequest{Draft: slices.Contains(argv, "--draft"), Head: head, Base: flagValue(argv, "--base"),
		Title: flagValue(argv, "--title")}, flagValue(argv, "--body-file"))
}

func open(s script.Script, state script.GitHub, pr script.PullRequest, bodyFile string) int {
	body, err := os.ReadFile(bodyFile)
	if err != nil {
		warn("PR の本文を読めない:", err)
		return exitFailed
	}
	pr.Number, pr.State, pr.Body = len(state.PullRequests)+1, stateOpen, string(body)
	pr.URL = fmt.Sprintf("https://github.com/%s/pull/%d", s.Repo, pr.Number)
	state.PullRequests = append(state.PullRequests, pr)
	if err := script.SaveGitHub(s.Scratch, state); err != nil {
		warn(err)
		return exitFailed
	}
	say(pr.URL)
	return 0
}

func originHead(branch string) string {
	out, err := git(".", "ls-remote", "origin", "refs/heads/"+branch)
	if err != nil {
		warn(err)
		return ""
	}
	head, _, _ := strings.Cut(out, "\t")
	return head
}

func api(s script.Script, path string) int {
	_, after, _ := strings.Cut(path, "commits/")
	sha, _, _ := strings.Cut(after, "/")
	if _, q, ok := strings.Cut(path, "head_sha="); ok {
		sha, _, _ = strings.Cut(q, "&")
	}
	unlock, err := lockState(s.Scratch)
	if err != nil {
		warn(err)
		return exitFailed
	}
	defer unlock()
	if err := script.AppendLine(s.Scratch, script.CIAsksFile, sha); err != nil {
		warn(err)
		return exitFailed
	}
	state, err := script.LoadGitHub(s.Scratch)
	if err != nil {
		warn(err)
		return exitFailed
	}
	at := slices.Index(state.CIHeads, sha)
	if at < 0 {
		at = len(state.CIHeads)
		state.CIHeads = append(state.CIHeads, sha)
		if err := script.SaveGitHub(s.Scratch, state); err != nil {
			warn(err)
			return exitFailed
		}
	}
	conclusion := "success"
	if at < s.CIFail {
		conclusion = "failure"
	}
	switch {
	case strings.Contains(path, "/check-runs"):
		return printJSON(map[string]any{"check_runs": []map[string]any{{"id": 1, "name": "check", "status": "completed",
			"conclusion": conclusion, "app": map[string]string{"slug": "github-actions"}}}})
	case strings.Contains(path, "/actions/runs"):
		return printJSON(map[string]any{"workflow_runs": []map[string]any{{"id": 1, "name": "ci", "status": "completed",
			"conclusion": conclusion, "run_attempt": 1}}})
	}
	return printJSON(map[string]any{"statuses": []any{}})
}

func printJSON(v any) int {
	raw, err := json.Marshal(v)
	if err != nil {
		warn("出力を作れない:", err)
		return exitFailed
	}
	say(string(raw))
	return 0
}

func flagValue(argv []string, key string) string {
	for i, a := range argv {
		if a == key && i+1 < len(argv) {
			return argv[i+1]
		}
	}
	return ""
}

func publish(s script.Script, argv []string) int {
	if len(argv) < 4 {
		warn("出し口の引数は <worktree> <base> <題名> <本文のファイル>")
		return exitFailed
	}
	worktree, base, title, bodyFile := argv[0], argv[1], argv[2], argv[3]
	count := lineCount(filepath.Join(s.Scratch, script.PublishesFile)) + 1
	rule := s.PublishRuleFor(count)
	branch, err := git(worktree, "branch", "--show-current")
	if err != nil {
		warn(err)
		return exitFailed
	}
	if err := script.AppendLine(s.Scratch, script.PublishesFile, map[string]any{"n": count, "branch": branch, "title": title}); err != nil {
		warn(err)
		return exitFailed
	}
	if rule.Fail {
		warn("偽の出し口: 台本どおり push の前に断った")
		return exitFailed
	}
	if _, err := git(worktree, "push", "-q", "origin", "HEAD:refs/heads/"+branch); err != nil {
		warn(err)
		return exitFailed
	}
	killParent(s, rule, "push")
	unlock, err := lockState(s.Scratch)
	if err != nil {
		warn(err)
		return exitFailed
	}
	defer unlock()
	state, err := script.LoadGitHub(s.Scratch)
	if err != nil {
		warn(err)
		return exitFailed
	}
	for _, pr := range state.PullRequests {
		if pr.Head == branch && pr.State == stateOpen {
			if !pr.Draft || pr.Base != base {
				warn("既存の PR が draft でないか base が違う:", pr.URL)
				return exitMismatch
			}
			say(pr.URL + " （既存。push のみ）")
			return 0
		}
	}
	if code := open(s, state, script.PullRequest{Draft: true, Head: branch, Base: base, Title: title}, bodyFile); code != 0 {
		return code
	}
	killParent(s, rule, "pr")
	return 0
}

func killParent(s script.Script, rule script.PublishRule, at string) {
	if rule.At != at {
		return
	}
	parent := os.Getppid()
	if err := script.AppendLine(s.Scratch, script.KillsFile, map[string]any{"at": at, "pid": parent}); err != nil {
		warn(err)
	}
	_ = syscall.Kill(parent, syscall.SIGKILL) // WHY: もう居なければ ESRCH で、落とす相手が居ないだけ
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %v: %w: %s", args, err, out)
	}
	return strings.TrimSpace(string(out)), nil
}

func lineCount(path string) int {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	return strings.Count(string(raw), "\n")
}

// WHY: PR の有無を見るのと作るのを同じロックの下でしないと、並んだ出し口が PR を2本作る
func lockState(scratch string) (func(), error) {
	lock, err := os.OpenFile(filepath.Join(scratch, script.GitHubFile+".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("偽の GitHub のロックを開けない: %w", err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		_ = lock.Close() // WHY: 取れなかったロックを閉じるだけ
		return nil, fmt.Errorf("偽の GitHub のロックを取れない: %w", err)
	}
	return func() {
		_ = lock.Close() // WHY: 閉じればロックも外れる
	}, nil
}

func warn(a ...any) {
	_, _ = fmt.Fprintln(os.Stderr, a...) // WHY: 標準エラーに書けなければ伝える先が無い
}

func say(a ...any) {
	_, _ = fmt.Fprintln(os.Stdout, a...) // WHY: 標準出力に書けなければ伝える先が無い
}
