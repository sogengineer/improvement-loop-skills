//declscope:core

package publish

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
)

const fakeGh = `#!/usr/bin/env bash
d="$FAKE_GH_DIR"
case "$1 $2" in
"pr list")
  if [ -f "$d/faillist" ]; then echo "network down" >&2; exit 1; fi
  tabs=0
  case "$#:$*" in
  '10:pr list --head feature/x --state open --json url,isDraft,baseRefName -q .[0] // empty | "\(.url)\t\(.isDraft)\t\(.baseRefName)"') tabs=1 ;;
  *" -q "*) echo "fake gh: $*" >&2; exit 9 ;;
  esac
  if [ -f "$d/switch" ]; then rm "$d/switch"; for m in "later work" "other work"; do git commit -q --allow-empty -m "$m"; git checkout -q -B feature/z; done; fi
  [ -f "$d/pr" ] || { [ $tabs = 1 ] || echo '[]'; exit 0; }
  read -r n state draft base < "$d/pr"
  case $tabs in
  1) [ "$state" != OPEN ] || printf 'https://example.test/pr/%s\t%s\t%s\n' "$n" "$draft" "$base" ;;
  *) oid=$(git ls-remote origin "refs/heads/$4" | cut -f1)
     printf '[{"number":%s,"state":"%s","isDraft":%s,"headRefOid":"%s"}]\n' "$n" "$state" "$draft" "$oid" ;;
  esac ;;
"pr create")
  if [ -f "$d/failcreate" ]; then rm "$d/failcreate"; echo "network down" >&2; exit 1; fi
  base=""; body=""; draft=false; printf '%s\n' "$@" > "$d/asked"
  while [ $# -gt 0 ]; do case "$1" in --draft) draft=true;; --base) base="$2";; --body-file) body="$2";; esac; shift; done
  echo "1 OPEN $draft $base" > "$d/pr"; cp "$body" "$d/body"; echo x >> "$d/creates"
  echo "https://example.test/pr/1" ;;
"api --paginate")
  case "$3" in
  "repos/{owner}/{repo}/commits/abc/check-runs?per_page=100") cat "$d/checkruns" ;;
  "repos/{owner}/{repo}/commits/abc/status?per_page=100") cat "$d/status" ;;
  "repos/{owner}/{repo}/actions/runs?head_sha=abc&per_page=100") cat "$d/runs" ;;
  *) echo "fake gh: $*" >&2; exit 9 ;;
  esac ;;
"run rerun")
  echo "$3 $4" >> "$d/reruns" ;;
"run view")
  [ "$3 $4 $5" = "--job 11 --log-failed" ] || { echo "fake gh: $*" >&2; exit 9; }
  printf 'check\tstep\t2026-01-02T03:04:05.1Z FAIL a.test.ts\ncheck\tstep\t2026-01-02T03:04:05.2Z ##[error]exit 1\ncheck\tstep\t2026-01-02T03:04:05.3Z Post job cleanup.\n' ;;
*) echo "fake gh: $*" >&2; exit 9 ;;
esac
`

// WHY: gh api の実物の形。ページが分かれると JSON の値が続けて並ぶ
func TestCIReadsChecksStatusesAndRunsOfOneCommit(t *testing.T) {
	o := setup(t)
	for name, body := range map[string]string{
		"checkruns": `{"total_count":3,"check_runs":[{"id":11,"name":"check","status":"completed","conclusion":"failure","app":{"slug":"github-actions"}},{"id":12,"name":"lint","status":"completed","conclusion":"skipped","app":{"slug":"github-actions"}}]}` +
			`{"total_count":3,"check_runs":[{"id":13,"name":"external","status":"in_progress","conclusion":null,"app":{"slug":"other"}}]}`,
		"status": `{"state":"failure","statuses":[{"context":"deploy","state":"error"},{"context":"preview","state":"pending"},{"context":"cla","state":"success"}]}`,
		"runs":   `{"total_count":1,"workflow_runs":[{"id":9,"name":"ci","status":"completed","conclusion":"failure","run_attempt":2}]}`,
	} {
		if err := os.WriteFile(filepath.Join(o.dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := o.pub.CI(context.Background(), "abc")
	if err != nil {
		t.Fatal(err)
	}
	want := shape.CIState{
		Checks: []shape.CICheck{{Name: "check", Done: true, Failed: true, Job: 11}, {Name: "lint", Done: true, Job: 12}, {Name: "external"},
			{Name: "deploy", Done: true, Failed: true}, {Name: "preview"}, {Name: "cla", Done: true}},
		Runs: []shape.CIRun{{ID: 9, Name: "ci", Done: true, Failed: true, Attempt: 2}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
	if err := o.pub.Rerun(context.Background(), 9); err != nil {
		t.Fatal(err)
	}
	if asked, err := os.ReadFile(filepath.Join(o.dir, "reruns")); err != nil || string(asked) != "9 --failed\n" {
		t.Fatalf("%q %v", asked, err)
	}
	log, err := o.pub.FailedLog(context.Background(), 11)
	if err != nil || log != "FAIL a.test.ts\n##[error]exit 1" {
		t.Fatalf("%q %v", log, err)
	}
}

func TestCIDropsOnlyACancelledRunThatALaterRunOfTheSameWorkflowReplaced(t *testing.T) {
	type run struct {
		workflow   int
		conclusion string
	}
	for name, c := range map[string]struct {
		runs   []run
		failed []string
	}{
		"取り消し→合格":           {[]run{{5, "cancelled"}, {5, "success"}}, nil},
		"落ち→合格":             {[]run{{5, "failure"}, {5, "success"}}, []string{"job1"}},
		"取り消し→取り消し":         {[]run{{5, "cancelled"}, {5, "cancelled"}}, []string{"job2"}},
		"別の workflow の取り消し": {[]run{{5, "cancelled"}, {6, "success"}}, []string{"job1"}},
	} {
		o := setup(t)
		checks, runs := make([]string, 0, len(c.runs)), make([]string, 0, len(c.runs))
		for i, r := range c.runs {
			n := i + 1
			checks = append(checks, fmt.Sprintf(`{"id":%d,"name":"job%d","status":"completed","conclusion":%q,"check_suite":{"id":%d},"app":{"slug":"github-actions"}}`, n, n, r.conclusion, 100+n))
			runs = append(runs, fmt.Sprintf(`{"id":%d,"name":"ci%d","workflow_id":%d,"check_suite_id":%d,"status":"completed","conclusion":%q,"run_attempt":1}`, n, n, r.workflow, 100+n, r.conclusion))
		}
		for file, body := range map[string]string{
			"checkruns": `{"check_runs":[` + strings.Join(checks, ",") + `]}`,
			"status":    `{"statuses":[]}`,
			"runs":      `{"workflow_runs":[` + strings.Join(runs, ",") + `]}`,
		} {
			if err := os.WriteFile(filepath.Join(o.dir, file), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		got, err := o.pub.CI(context.Background(), "abc")
		if err != nil {
			t.Fatal(err)
		}
		var failed, failedRuns []string
		for _, check := range got.Checks {
			if check.Failed {
				failed = append(failed, check.Name)
			}
		}
		for _, r := range got.Runs {
			if r.Failed {
				failedRuns = append(failedRuns, strings.Replace(r.Name, "ci", "job", 1))
			}
		}
		if !reflect.DeepEqual(failed, c.failed) || !reflect.DeepEqual(failedRuns, c.failed) {
			t.Errorf("%s: 落ちた検査 %v・run %v（期待 %v）", name, failed, failedRuns, c.failed)
		}
	}
}

type outlet struct {
	pub    wrap.PublishPort
	dir    string
	wt     string
	origin string
	env    []string
}

func git(t *testing.T, dir string, env []string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

// WHY: PATH の頭に偽の gh を置かないと、付属のスクリプトが本物の GitHub に PR を作る
func setup(t *testing.T) outlet {
	t.Helper()
	tmp := t.TempDir()
	bin, state, wt := filepath.Join(tmp, "bin"), filepath.Join(tmp, "gh"), filepath.Join(tmp, "wt")
	for _, d := range []string{bin, state, wt} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(fakeGh), 0o755); err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(), "HOME="+tmp, "FAKE_GH_DIR="+state, "PATH="+bin+":"+os.Getenv("PATH"),
		"GIT_CONFIG_GLOBAL="+filepath.Join(tmp, "none"), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	origin := filepath.Join(tmp, "origin.git")
	git(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	git(t, wt, env, "init", "-q", "-b", "main")
	git(t, wt, env, "remote", "add", "origin", origin)
	if err := os.WriteFile(filepath.Join(wt, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, wt, env, "add", ".")
	git(t, wt, env, "commit", "-q", "-m", "base")
	git(t, wt, env, "push", "-q", "origin", "main")
	git(t, wt, env, "checkout", "-q", "-b", "feature/x")
	if err := os.WriteFile(filepath.Join(wt, "b.txt"), []byte("b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, wt, env, "add", ".")
	git(t, wt, env, "commit", "-q", "-m", "work")
	return outlet{pub: NewPublisher(filepath.Join(bin, "gh"), "", wt, "main", env), dir: state, wt: wt, origin: origin, env: env}
}

func (o outlet) creates(t *testing.T) int {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(o.dir, "creates"))
	if err != nil {
		return 0
	}
	return strings.Count(string(raw), "x")
}

func (o outlet) put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (o outlet) refs(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", o.origin, "for-each-ref"}, args...)...).Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestPublishTwiceMakesOnePullAndKeepsTheFirstBody(t *testing.T) {
	o := setup(t)
	ctx := context.Background()
	if n, state, _, err := o.pub.Pull(ctx, "feature/x"); err != nil || n != 0 || state != "" {
		t.Fatalf("初めは PR が無い: %d %q %v", n, state, err)
	}
	if n, err := o.pub.Publish(ctx, "feature/x", "題", "最初の本文", false); err != nil || n != 1 {
		t.Fatalf("公開 %d %v", n, err)
	}
	if n, err := o.pub.Publish(ctx, "feature/x", "題", "出し直しの本文", true); err != nil || n != 1 {
		t.Fatalf("出し直し %d %v", n, err)
	}
	body, err := os.ReadFile(filepath.Join(o.dir, "body"))
	if err != nil {
		t.Fatal(err)
	}
	if o.creates(t) != 1 || string(body) != "最初の本文" {
		t.Fatalf("PR %d 本・本文 %q", o.creates(t), body)
	}
	asked, err := os.ReadFile(filepath.Join(o.dir, "asked"))
	args := strings.Split(strings.TrimSpace(string(asked)), "\n")
	if want := "pr create --draft --base main --head feature/x --title 題 --body-file"; err != nil || strings.Join(args[:len(args)-1], " ") != want {
		t.Fatalf("PR の作り方 %q %v", args, err)
	}
	n, state, _, err := o.pub.Pull(ctx, "feature/x")
	if err != nil || n != 1 || state != "draft" {
		t.Fatalf("状態 %d %q %v", n, state, err)
	}
}

func TestACrashBetweenPushAndCreateStillEndsWithOnePull(t *testing.T) {
	o := setup(t)
	if err := os.WriteFile(filepath.Join(o.dir, "failcreate"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := o.pub.Publish(ctx, "feature/x", "題", "本文", false); err == nil {
		t.Fatal("PR の作成が落ちたのに成功した")
	}
	if n, err := o.pub.Publish(ctx, "feature/x", "題", "本文", false); err != nil || n != 1 {
		t.Fatalf("起こし直し %d %v", n, err)
	}
	if o.creates(t) != 1 {
		t.Fatalf("PR %d 本", o.creates(t))
	}
}

func TestTheScriptIsToldToOnlyUpdateAnExistingPull(t *testing.T) {
	script := filepath.Join(t.TempDir(), "publish.sh")
	if err := os.WriteFile(script, []byte(`echo "[$PUBLISH_EXISTING_ONLY]" >&2; exit 3`), 0o755); err != nil {
		t.Fatal(err)
	}
	pub := NewPublisher("gh", script, t.TempDir(), "main", nil)
	for existingOnly, want := range map[bool]string{true: "[1]", false: "[]"} {
		var refused *wrap.RefusedError
		if _, err := pub.Publish(context.Background(), "feature/x", "題", "本文", existingOnly); !errors.As(err, &refused) || refused.Text != want {
			t.Fatalf("%v: %v", existingOnly, err)
		}
	}
}

func TestTheBundledScriptRefusesAndLeavesTheRemoteAlone(t *testing.T) {
	for name, c := range map[string]struct {
		arrange      func(outlet)
		existingOnly bool
		want         string
	}{
		"feature/ でないブランチ": {func(o outlet) { git(t, o.wt, o.env, "checkout", "-q", "-b", "develop") }, false, "push しない: develop"},
		"bugfix/ のブランチ":    {func(o outlet) { git(t, o.wt, o.env, "checkout", "-q", "-b", "bugfix/x") }, false, "push しない: bugfix/x"},
		"feature/ が途中にある名": {func(o outlet) { git(t, o.wt, o.env, "checkout", "-q", "-b", "release/feature/x") }, false, "push しない: release/feature/x"},
		"新しいファイルを見せない設定": {func(o outlet) {
			git(t, o.wt, o.env, "config", "status.showUntrackedFiles", "no")
			o.put(t, filepath.Join(o.wt, "c.txt"), "c\n")
		}, false, "c.txt"},
		"ブランチの外":         {func(o outlet) { git(t, o.wt, o.env, "checkout", "-q", "--detach") }, false, "ブランチの外"},
		"コミットしていない変更":    {func(o outlet) { o.put(t, filepath.Join(o.wt, "c.txt"), "c\n") }, false, "c.txt"},
		"進んだコミットが無い":     {func(o outlet) { git(t, o.wt, o.env, "checkout", "-q", "-b", "feature/y", "main") }, false, "進んだコミットが無い"},
		"人が取り込み先を替えた PR": {func(o outlet) { o.put(t, filepath.Join(o.dir, "pr"), "5 OPEN true develop\n") }, false, "develop に替えた"},
		"人が draft を外した PR": {func(o outlet) {
			o.put(t, filepath.Join(o.dir, "pr"), "5 OPEN false main\n")
			git(t, o.wt, o.env, "push", "-q", "origin", "feature/x")
			git(t, o.wt, o.env, "commit", "-q", "--allow-empty", "-m", "more work")
		}, false, "draft を外した"},
		"人が閉じた PR": {func(o outlet) { o.put(t, filepath.Join(o.dir, "pr"), "5 CLOSED true main\n") }, true, "開いている PR がもう無い"},
	} {
		o := setup(t)
		c.arrange(o)
		before := o.refs(t)
		_, err := o.pub.Publish(context.Background(), "feature/x", "題", "本文", c.existingOnly)
		var refused *wrap.RefusedError
		if !errors.As(err, &refused) || !strings.Contains(refused.Text, c.want) {
			t.Errorf("%s: 断らない: %v", name, err)
		}
		if o.refs(t) != before || o.creates(t) != 0 {
			t.Errorf("%s: 断ったのに、push したか PR を作った", name)
		}
	}
}

func TestTheBundledScriptPushesNothingWhenItCannotAsk(t *testing.T) {
	for name, arrange := range map[string]func(outlet){
		"gh":     func(o outlet) { o.put(t, filepath.Join(o.dir, "faillist"), "") },
		"origin": func(o outlet) { git(t, o.wt, o.env, "remote", "set-url", "origin", filepath.Join(o.dir, "gone")) },
	} {
		o := setup(t)
		arrange(o)
		before := o.refs(t)
		_, err := o.pub.Publish(context.Background(), "feature/x", "題", "本文", false)
		var refused *wrap.RefusedError
		if err == nil || errors.As(err, &refused) {
			t.Errorf("%s: 聞けないのを失敗として返さない: %v", name, err)
		}
		if o.refs(t) != before || o.creates(t) != 0 {
			t.Errorf("%s: 聞けないのに、push したか PR を作った", name)
		}
	}
}

func TestTheBundledScriptPushesOnlyTheBranchItLookedAt(t *testing.T) {
	for name, arrange := range map[string]func(outlet){
		"途中でブランチが替わる": func(o outlet) { o.put(t, filepath.Join(o.dir, "switch"), "") },
		"タグも送る設定": func(o outlet) {
			git(t, o.wt, o.env, "config", "push.followTags", "true")
			git(t, o.wt, o.env, "tag", "-a", "-m", "local only", "v9")
		},
	} {
		o := setup(t)
		arrange(o)
		if n, err := o.pub.Publish(context.Background(), "feature/x", "題", "本文", false); err != nil || n != 1 {
			t.Errorf("%s: 公開 %d %v", name, n, err)
		}
		if got := o.refs(t, "--format=%(refname) %(contents:subject)"); got != "refs/heads/feature/x work\nrefs/heads/main base\n" {
			t.Errorf("%s: 見たブランチのほかを push した: %q", name, got)
		}
	}
}

func TestTheBundledScriptFetchesAgainWhenAnotherLaneMovedTheRefFirst(t *testing.T) {
	o := setup(t)
	busy, lane := filepath.Join(o.dir, "busy"), filepath.Join(o.dir, "..", "bin", "git")
	o.put(t, busy, "")
	o.put(t, lane, "#!/bin/sh\nPATH=\"${PATH#*:}\"\n[ \"$1\" != fetch ] || ! rm '"+busy+"' 2>/dev/null || { echo 'cannot lock ref' >&2; exit 1; }\nexec git \"$@\"\n")
	if err := os.Chmod(lane, 0o755); err != nil {
		t.Fatal(err)
	}
	if n, err := o.pub.Publish(context.Background(), "feature/x", "題", "本文", false); err != nil || n != 1 {
		t.Fatalf("取り込みの取り合いに負けると PR が出ない: %d %v", n, err)
	}
	if _, err := os.Stat(busy); !os.IsNotExist(err) {
		t.Fatalf("取り合いに負ける場面にならなかった: %v", err)
	}
}

func TestAPullTakenOutOfDraftStillTakesTheMainline(t *testing.T) {
	o := setup(t)
	o.put(t, filepath.Join(o.dir, "pr"), "5 OPEN false main\n")
	git(t, o.wt, o.env, "push", "-q", "origin", "feature/x")
	git(t, o.wt, o.env, "checkout", "-q", "main")
	git(t, o.wt, o.env, "commit", "-q", "--allow-empty", "-m", "another pull was merged")
	// WHY: origin の名で push すると手元の origin/main も進み、スクリプトが取ってこなくても通る
	git(t, o.wt, o.env, "push", "-q", o.origin, "main")
	git(t, o.wt, o.env, "checkout", "-q", "feature/x")
	git(t, o.wt, o.env, "merge", "-q", "--no-edit", "main")
	if n, err := o.pub.Publish(context.Background(), "feature/x", "題", "本文", true); err != nil || n != 5 {
		t.Fatalf("取り込みを push しない: %d %v", n, err)
	}
	if o.refs(t, "--contains", "main", "refs/heads/feature/x") == "" {
		t.Fatal("PR のブランチに main が入っていない")
	}
	n, state, _, err := o.pub.Pull(context.Background(), "feature/x")
	if err != nil || n != 5 || state != "open" {
		t.Fatalf("状態 %d %q %v", n, state, err)
	}
}
