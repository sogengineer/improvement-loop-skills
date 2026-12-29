//declscope:core

package packaging

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var npmVersions = []string{skillsVersion + "-darwin-arm64", skillsVersion + "-darwin-x64",
	skillsVersion + "-linux-arm64", skillsVersion + "-linux-x64", skillsVersion}

type published struct {
	repository
	state string
}

func (p published) git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	got := p.run(t, dir, "git", args...)
	if got.code != 0 {
		t.Fatalf("git %v: %+v", args, got)
	}
	return strings.TrimSpace(got.out)
}

func newPublished(t *testing.T) published {
	t.Helper()
	r := newRepository(t)
	p := published{repository: r, state: filepath.Join(r.dir, "state")}
	origin := filepath.Join(r.dir, "origin.git")
	if err := os.MkdirAll(filepath.Join(p.state, "registry"), 0o755); err != nil {
		t.Fatal(err)
	}
	p.git(t, r.dir, "init", "--quiet", "--bare", "--initial-branch=main", origin)
	write(t, filepath.Join(r.root, ".gitignore"), "/dist/\n", 0o644)
	p.git(t, r.root, "init", "--quiet", "--initial-branch=main")
	p.git(t, r.root, "add", ".")
	p.git(t, r.root, "commit", "--quiet", "-m", "release")
	p.git(t, r.root, "remote", "add", "origin", origin)
	p.git(t, r.root, "push", "--quiet", "origin", "main")

	p.env["FAKE_STATE"] = p.state
	p.fake(t, "npm", `echo "npm $*" >>"$FAKE_LOG"
case "$1" in
whoami)
	[ -z "${FAKE_LOGGED_OUT:-}" ] || exit 1
	echo publisher
	;;
view)
	if [ -f "$FAKE_STATE/registry/$2" ]; then cat "$FAKE_STATE/registry/$2"; exit 0; fi
	[ -n "$(ls "$FAKE_STATE/registry")" ] || { echo "npm error code E404" >&2; exit 1; }
	;;
publish)
	name=$(basename "$2" .tgz)
	version=${name#improvement-loop-}
	if [ -p /dev/fd/0 ] || [ -p /dev/fd/1 ]; then echo "入出力がパイプにつながっている $version" >&2; fi
	if read -r line; then echo "標準入力を読めた: $line"; fi
	echo "本人確認の案内 $version" >&2
	[ "$version" != "${FAKE_PUBLISH_FAIL:-}" ] || exit 1
	bsdtar -xzOf "$2" package/package.json | sed -n 's/.*"gitHead": "\([^"]*\)".*/\1/p' >"$FAKE_STATE/registry/improvement-loop@$version"
	bsdtar -xzOf "$2" package/LICENSE >>"$FAKE_STATE/licenses"
	;;
esac`)
	p.env["FAKE_ORIGIN"] = origin
	p.fake(t, "gh", `echo "gh $*" >>"$FAKE_LOG"
[ "$2" != view ] || exec test -f "$FAKE_STATE/release-$3"
[ "${FAKE_CREATE_FAIL:-}" != 作る前 ] || exit 1
name=$3
while [ $# -gt 0 ]; do
	case $1 in
	--notes-file) cp "$2" "$FAKE_STATE/notes" ;;
	--target) git -C "$FAKE_ORIGIN" tag "$name" "$2" ;;
	esac
	shift
done
touch "$FAKE_STATE/release-$name"
[ -z "${FAKE_CREATE_FAIL:-}" ]`)
	return p
}

func (p published) release(t *testing.T) result {
	t.Helper()
	return p.run(t, p.dir, filepath.Join(p.root, "packaging", "release"))
}

// WHY: go の呼び方は組み立ての試験が見るので、外へ出る命令だけを順に比べる
func (p published) takeCalls(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, line := range p.logged() {
		if strings.HasPrefix(line, "npm ") || strings.HasPrefix(line, "gh ") {
			out = append(out, line)
		}
	}
	if err := os.RemoveAll(p.log); err != nil {
		t.Fatal(err)
	}
	return out
}

const whoami = `npm whoami`

func view(npmVersion string) string { return "npm view improvement-loop@" + npmVersion + " gitHead" }

func publish(npmVersion string) string {
	tag := strings.TrimPrefix(npmVersion, skillsVersion+"-")
	if npmVersion == skillsVersion {
		tag = "latest"
	}
	return "npm publish <dist>/improvement-loop-" + npmVersion + ".tgz --tag " + tag + " --access public"
}

func expectCalls(t *testing.T, got []string, head string, want []string) {
	t.Helper()
	dist := regexp.MustCompile(`\S+/loop-release\.\w+/dist/`)
	notes := regexp.MustCompile(`\S+/loop-release\.\w+/notes\.md`)
	for i, line := range got {
		got[i] = notes.ReplaceAllString(dist.ReplaceAllString(line, "<dist>/"), "<notes>")
		got[i] = strings.ReplaceAll(got[i], head, "<head>")
	}
	if !slices.Equal(got, want) {
		t.Errorf("呼び方が違う:\n%s\n期待:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

const (
	viewRelease   = "gh release view v" + skillsVersion + " -R sogengineer/improvement-loop-skills"
	createRelease = "gh release create v" + skillsVersion + " -R sogengineer/improvement-loop-skills --target <head> --title " +
		skillsVersion + " --notes-file <notes> --latest"
)

func everything() []string {
	want := []string{whoami}
	for _, v := range npmVersions {
		want = append(want, view(v), publish(v))
	}
	return append(want, viewRelease, createRelease)
}

func TestReleasePublishesThePlatformsThenTheEntryThenTheGitHubRelease(t *testing.T) {
	t.Parallel()
	p := newPublished(t)
	head := p.git(t, p.root, "rev-parse", "HEAD")
	got := p.release(t)
	if got.code != 0 {
		t.Fatalf("版を出せない: %+v", got)
	}
	expectCalls(t, p.takeCalls(t), head, everything())
	// WHY: npm の本人確認は端末が要るので、入力と出力がそのまま渡ることを見る
	if !strings.Contains(got.out, "標準入力を読めた: 標準入力の行\n") || !strings.Contains(got.errOut, "本人確認の案内 "+skillsVersion+"\n") ||
		strings.Contains(got.errOut, "パイプにつながっている") {
		t.Errorf("npm publish の入出力がつなぎ替わっている: %+v", got)
	}
	for _, v := range npmVersions {
		if registered := read(t, filepath.Join(p.state, "registry", "improvement-loop@"+v)); registered != head+"\n" {
			t.Errorf("%s の gitHead が HEAD でない: %q", v, registered)
		}
	}
	if notes := read(t, filepath.Join(p.state, "notes")); strings.TrimSpace(notes) != "## この版で変わること\n\n- 新しい事" {
		t.Errorf("本文が変更の記録の節でない: %q", notes)
	}
	if left, err := os.ReadDir(p.tmp); err != nil || len(left) != 0 {
		t.Errorf("一時のフォルダが残った: %v %v", left, err)
	}
}

func TestReleaseShipsOnlyWhatTheTaggedCommitHolds(t *testing.T) {
	t.Parallel()
	p := newPublished(t)
	p.env["FAKE_EDIT"] = filepath.Join(p.root, "LICENSE")
	if got := p.release(t); got.code != 0 {
		t.Fatalf("版を出せない: %+v", got)
	}
	if got := read(t, filepath.Join(p.state, "licenses")); got != strings.Repeat("自分のライセンス\n", len(npmVersions)) {
		t.Errorf("組んでいる間に書き換えた物が、配る物に入った: %q", got)
	}
}

func TestReleaseResumesAfterAStopAndSkipsWhatIsAlreadyPublished(t *testing.T) {
	t.Parallel()
	p := newPublished(t)
	head := p.git(t, p.root, "rev-parse", "HEAD")
	p.env["FAKE_PUBLISH_FAIL"] = npmVersions[2]
	got := p.release(t)
	if got.code != 1 || !strings.Contains(got.errOut, "もう一度流すと、続きから進む") || !strings.Contains(got.errOut, "数分") {
		t.Fatalf("1 と流し直しの案内を期待する: %+v", got)
	}
	expectCalls(t, p.takeCalls(t), head, []string{whoami, view(npmVersions[0]), publish(npmVersions[0]),
		view(npmVersions[1]), publish(npmVersions[1]), view(npmVersions[2]), publish(npmVersions[2])})

	delete(p.env, "FAKE_PUBLISH_FAIL")
	p.env["FAKE_CREATE_FAIL"] = "作る前"
	got = p.release(t)
	if got.code != 1 || !strings.Contains(got.errOut, "gh release create が失敗した") {
		t.Fatalf("1 と Release の失敗を期待する: %+v", got)
	}
	if !strings.Contains(got.out, npmVersions[0]+" は公開済み") {
		t.Errorf("飛ばしたことを知らせていない: %q", got.out)
	}
	expectCalls(t, p.takeCalls(t), head, []string{whoami, view(npmVersions[0]), view(npmVersions[1]),
		view(npmVersions[2]), publish(npmVersions[2]), view(npmVersions[3]), publish(npmVersions[3]),
		view(npmVersions[4]), publish(npmVersions[4]), viewRelease, createRelease})

	seen := make([]string, 0, len(npmVersions)+3)
	seen = append(seen, whoami)
	for _, v := range npmVersions {
		seen = append(seen, view(v))
	}
	seen = append(seen, viewRelease)
	// WHY: GitHub の側では Release と tag ができた後に、返事が届かないことがある
	p.env["FAKE_CREATE_FAIL"] = "作った後"
	if got := p.release(t); got.code != 1 {
		t.Fatalf("1 を期待する: %+v", got)
	}
	expectCalls(t, p.takeCalls(t), head, append(slices.Clone(seen), createRelease))

	delete(p.env, "FAKE_CREATE_FAIL")
	if got := p.release(t); got.code != 0 || !strings.Contains(got.out, "Release v"+skillsVersion+" は作成済み") {
		t.Fatalf("流し直せないか、作成済みと知らせていない: %+v", got)
	}
	expectCalls(t, p.takeCalls(t), head, seen)
}

func TestReleaseAcceptsAnAnnotatedTagOnTheSameCommit(t *testing.T) {
	t.Parallel()
	p := newPublished(t)
	p.git(t, p.root, "tag", "-a", "-m", "先に付けた tag", "v"+skillsVersion)
	p.git(t, p.root, "push", "--quiet", "origin", "v"+skillsVersion)
	if got := p.release(t); got.code != 0 {
		t.Fatalf("同じコミットの tag を、別のコミットの物と読んだ: %+v", got)
	}
}

func TestReleaseStopsAtAVersionPublishedFromAnotherCommit(t *testing.T) {
	t.Parallel()
	p := newPublished(t)
	head := p.git(t, p.root, "rev-parse", "HEAD")
	write(t, filepath.Join(p.state, "registry", "improvement-loop@"+npmVersions[1]), commit+"\n", 0o644)
	got := p.release(t)
	if got.code != 1 || !strings.Contains(got.errOut, npmVersions[1]+" は別のコミットから公開されている。版を上げる") {
		t.Fatalf("1 と版を上げる案内を期待する: %+v", got)
	}
	expectCalls(t, p.takeCalls(t), head, []string{whoami, view(npmVersions[0]), publish(npmVersions[0]), view(npmVersions[1])})
}

func TestReleaseRefusesBeforePublishingAnything(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		arrange func(*testing.T, published)
		message string
		calls   []string
	}{
		"コミットしていない変更がある": {func(t *testing.T, p published) {
			write(t, filepath.Join(p.root, "新しいファイル"), "x", 0o644)
		}, "コミットしていない変更", nil},
		"HEAD が origin の main でない": {func(t *testing.T, p published) {
			p.git(t, p.root, "commit", "--quiet", "--allow-empty", "-m", "local")
		}, "origin/main と違う", nil},
		"前に出した tag が別のコミットに残っている": {func(t *testing.T, p published) {
			p.git(t, p.root, "commit", "--quiet", "--allow-empty", "-m", "前の Release")
			p.git(t, p.root, "push", "--quiet", "origin", "HEAD:refs/tags/v"+skillsVersion)
			p.git(t, p.root, "checkout", "--quiet", "-B", "main", "origin/main")
		}, "tag が別のコミットにもうある", nil},
		"変更の記録に節が無い": {func(t *testing.T, p published) {
			write(t, filepath.Join(p.root, "CHANGELOG.md"), "# 変更の記録\n\n## 1.0.0\n\n- 古い事\n", 0o644)
			p.git(t, p.root, "commit", "--quiet", "-am", "no section")
			p.git(t, p.root, "push", "--quiet", "origin", "main")
		}, "の節が無い", nil},
		"npm の本人確認が通らない": {func(_ *testing.T, p published) { p.env["FAKE_LOGGED_OUT"] = "yes" },
			"npm login でつないでから、もう一度流す", []string{whoami}},
	}
	for name, c := range cases {
		name, c := name, c
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newPublished(t)
			c.arrange(t, p)
			got := p.release(t)
			if got.code != 1 || !strings.Contains(got.errOut, c.message) {
				t.Errorf("1 と %q を期待する: %+v", c.message, got)
			}
			if calls := p.takeCalls(t); !slices.Equal(calls, c.calls) {
				t.Errorf("外へ出る命令の呼び方が違う: %q", calls)
			}
		})
	}
}
