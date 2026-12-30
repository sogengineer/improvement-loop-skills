//declscope:core

package pullwrite

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/pullflow"
	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/source"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	sha  = "0123456789abcdef0123456789abcdef01234567"
	diff = "diff --git a/f b/f\nindex 1111111..2222222 100644\n--- a/f\n+++ b/f\n@@ -1,3 +1,3 @@\n a\n-b\n+c\n d\n"
)

// WHY: 本物の gh が PATH に残ると試験が GitHub へ書くので、偽の gh を必ず先頭に置く
type fakeGH struct {
	t   *testing.T
	dir string
}

func newFakeGH(t *testing.T) (fakeGH, *writer, *bytes.Buffer) {
	t.Helper()
	bin, dir := t.TempDir(), t.TempDir()
	script := `#!/bin/sh
d="` + dir + `"
printf 'GH_REPO=%s %s\n' "$GH_REPO" "$*" >> "$d/calls"
if [ -n "${GH_DEBUG-$DEBUG}" ]; then echo '{"title":"why a PR is not mergeable"}' >&2; fi
if [ -f "$d/slow" ]; then exec sleep 5; fi
if [ -s "$d/fail" ]; then cat "$d/fail" >&2; exit 1; fi
if [ -f "$d/fail" ]; then echo "boom
second" >&2; exit 1; fi
case "$*" in
*/compare/*) cat "$d/diff" 2>/dev/null ;;
*check-runs*) cat "$d/checks" 2>/dev/null ;;
*/status\?*) cat "$d/status" 2>/dev/null ;;
*actions/runs*) cat "$d/runs" 2>/dev/null ;;
esac
exit 0
`
	if err := errors.Join(os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o600), os.Chmod(filepath.Join(bin, "gh"), 0o700)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GH_REPO", "")
	log := &bytes.Buffer{}
	g, ok := New(&source.GitHub{}, log).(*writer)
	if !ok {
		t.Fatal("型が違う")
	}
	return fakeGH{t: t, dir: dir}, g, log
}

func (f fakeGH) set(name, body string) {
	f.t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, name), []byte(body), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

func (f fakeGH) calls() []string {
	raw, _ := os.ReadFile(filepath.Join(f.dir, "calls")) // WHY: 無ければ0回
	return strings.Split(string(raw), "\n")[:strings.Count(string(raw), "\n")]
}

func TestWritesPassExactlyTheseArguments(t *testing.T) {
	gh, g, _ := newFakeGH(t)
	if err := errors.Join(g.Merge("o/r", 7, sha), g.SetDraft("o/r", 7, false), g.SetDraft("o/r", 7, true)); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"GH_REPO= pr merge 7 -R o/r --merge --match-head-commit " + sha,
		"GH_REPO= pr ready 7 -R o/r",
		"GH_REPO= pr ready 7 -R o/r --undo",
	}
	if got := gh.calls(); !slices.Equal(got, want) {
		t.Fatalf("%q", got)
	}
}

func TestBadArgumentsNeverStartGH(t *testing.T) {
	gh, g, _ := newFakeGH(t)
	for _, number := range []int{0, -1} {
		if g.Merge("o/r", number, sha) == nil || g.SetDraft("o/r", number, false) == nil {
			t.Error("番号", number)
		}
	}
	for _, head := range []string{"", "abc", strings.ToUpper(sha), sha + "0", "-" + sha[1:]} {
		_, ok := g.Checks("o/r", head)
		if g.Merge("o/r", 1, head) == nil || ok || g.Patch("o/r", "main", head) != "" {
			t.Error("コミット", head)
		}
	}
	for _, repo := range []string{"", "o", "-o/r", "o/r/x", "o/r --admin"} {
		_, ok := g.Checks(repo, sha)
		if g.Merge(repo, 1, sha) == nil || g.SetDraft(repo, 1, true) == nil || ok || g.Patch(repo, "main", sha) != "" {
			t.Error("リポジトリ", repo)
		}
	}
	for _, base := range []string{"", "-main", "a..b", "a b", "a\nb", "a\x7f"} {
		if g.Patch("o/r", base, sha) != "" {
			t.Errorf("base %q", base)
		}
	}
	if got := gh.calls(); len(got) != 0 {
		t.Fatalf("gh を起こした: %q", got)
	}
	long := sha + sha[:24]
	if err := g.Merge("o/r", 1, long); err != nil {
		t.Fatal("64字のコミット", err)
	}
}

func TestOnlyAKnownRefusalIsCalledRefused(t *testing.T) {
	gh, g, _ := newFakeGH(t)
	refused := []string{
		"X Pull request o/r#1 is not mergeable: the merge commit cannot be cleanly created.",
		"GraphQL: Head branch was modified. Review and try the merge again. (mergePullRequest)",
	}
	unknown := []string{
		"GraphQL: Something went wrong while executing your query. (mergePullRequest)",
		"error connecting to api.github.com",
		"HTTP 502: Bad Gateway (https://api.github.com/graphql)",
		"GraphQL: Could not resolve to a Repository. (repository)",
	}
	for i, said := range append(append([]string{}, refused...), unknown...) {
		gh.set("fail", said)
		if err := g.Merge("o/r", 1, sha); err == nil || errors.Is(err, pullflow.ErrRefused) != (i < len(refused)) {
			t.Errorf("%q: %v", said, err)
		}
	}
	gh.set("slow", "")
	err := told(g.write(100*time.Millisecond, true, "pr", "merge", "1"))
	if err == nil || errors.Is(err, pullflow.ErrRefused) {
		t.Error("打ち切り", err)
	}
}

// WHY: 通信の記録を出させると、PR の題の字だけで、返事の無いマージが断られたことになる
func TestTheTitleInATrafficLogIsNotARefusal(t *testing.T) {
	gh, g, _ := newFakeGH(t)
	gh.set("fail", "error connecting to api.github.com")
	for _, name := range []string{"GH_DEBUG", "DEBUG"} {
		t.Setenv(name, "api")
		if err := g.Merge("o/r", 1, sha); err == nil || errors.Is(err, pullflow.ErrRefused) {
			t.Error(name, err)
		}
	}
}

func TestAFailureIsReturnedAndLoggedOnOneLine(t *testing.T) {
	gh, g, log := newFakeGH(t)
	gh.set("fail", "")
	if g.Merge("o/r", 1, sha) == nil || g.SetDraft("o/r", 1, true) == nil {
		t.Fatal("失敗が誤りにならない")
	}
	lines := strings.Split(strings.TrimSpace(log.String()), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], "boom second") {
		t.Fatalf("%q", log)
	}
}

func TestTheFailureIsLoggedInTheChosenLanguage(t *testing.T) {
	gh, _, _ := newFakeGH(t)
	gh.set("fail", "")
	log := &bytes.Buffer{}
	g := New(&source.GitHub{}, log, message.English)
	if g.SetDraft("o/r", 1, false) == nil || g.SetDraft("o/r", 0, false) == nil {
		t.Fatal("失敗が誤りにならない")
	}
	lines := strings.Split(strings.TrimSpace(log.String()), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "gh pr ready 1 -R o/r failed: ") || !strings.HasPrefix(lines[1], "Arguments that can't") {
		t.Fatalf("%q", log)
	}
}

func TestPatchIsTheSameForTheSameDiffAtAnotherLine(t *testing.T) {
	gh, g, _ := newFakeGH(t)
	of := func(head, body string) string {
		gh.set("diff", body)
		return g.Patch("o/r", "release/x", head)
	}
	first := of(sha, diff)
	moved := of(strings.Repeat("1", 40), strings.Replace(diff, "@@ -1,3 +1,3 @@", "@@ -10,3 +10,3 @@", 1))
	spaced := of(strings.Repeat("2", 40), strings.Replace(diff, "+c", "+c ", 1))
	if first == "" || moved != first || spaced == first || spaced == "" {
		t.Fatalf("%q %q %q", first, moved, spaced)
	}
	call := gh.calls()[0]
	if want := "GH_REPO= api -H Accept: application/vnd.github.diff repos/o/r/compare/release%2Fx..." + sha; call != want {
		t.Fatal(call)
	}
	if got := of(sha, ""); got != first || len(gh.calls()) != 3 {
		t.Fatalf("取れた物を聞き直した: %q %d", got, len(gh.calls()))
	}
}

func TestAPatchThatCannotBeTakenIsEmptyAndKeptForAWhile(t *testing.T) {
	gh, g, _ := newFakeGH(t)
	for i, broken := range []string{"empty", "refused"} {
		head := strings.Repeat(string(rune('a'+i)), 40)
		if broken == "refused" {
			gh.set("fail", "")
		}
		for range [2]int{} {
			if got := g.Patch("o/r", "main", head); got != "" || len(gh.calls()) != i+1 {
				t.Fatalf("%s: %q %q", broken, got, gh.calls())
			}
		}
	}
	if err := os.Remove(filepath.Join(gh.dir, "fail")); err != nil {
		t.Fatal(err)
	}
	gh.set("diff", diff)
	for key, kept := range g.patches {
		kept.until -= domain.Instant(patchRetry)
		g.patches[key] = kept
	}
	if g.Patch("o/r", "main", strings.Repeat("a", 40)) == "" {
		t.Fatal("控えの期限の後に聞かない")
	}
}

func TestChecksAreJudgedLikeTheEngine(t *testing.T) {
	for name, one := range map[string]struct {
		checks string
		want   pulls.Checks
	}{
		"落ち": {`{"check_runs":[{"name":"a","status":"completed","conclusion":"failure"},{"name":"b","status":"queued"}]}`, pulls.ChecksFailed},
		"途中": {`{"check_runs":[{"name":"a","status":"in_progress"}]}`, pulls.ChecksRunning},
		"無し": {`{"check_runs":[]}`, pulls.ChecksNone},
		"通過": {`{"check_runs":[{"name":"a","status":"completed","conclusion":"success"}]}`, pulls.ChecksPassed},
	} {
		gh, g, log := newFakeGH(t)
		gh.set("checks", one.checks)
		got, ok := g.Checks("o/r", sha)
		if !ok || got != one.want {
			t.Errorf("%s: %v %s %s", name, ok, got, log)
		}
		if call := gh.calls()[0]; !strings.HasPrefix(call, "GH_REPO=o/r api --paginate repos/{owner}/{repo}/commits/"+sha) {
			t.Errorf("%s: %s", name, call)
		}
	}
	gh, g, log := newFakeGH(t)
	gh.set("fail", "")
	if _, ok := g.Checks("o/r", sha); ok || log.Len() == 0 {
		t.Fatal("聞けないのに合否が出た")
	}
}
