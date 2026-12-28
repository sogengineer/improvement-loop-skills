//declscope:core

package packaging

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type published struct {
	repository
	tap, state string
}

func (p published) git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	got := p.run(t, dir, "git", args...)
	if got.code != 0 {
		t.Fatalf("git %v: %+v", args, got)
	}
	return strings.TrimSpace(got.out)
}

// WHY: tap の既定のブランチを main にすると、ブランチ名を決め打ちした push を見逃す
func newPublished(t *testing.T) published {
	t.Helper()
	r := newRepository(t)
	p := published{repository: r, tap: filepath.Join(r.dir, "tap.git"), state: filepath.Join(r.dir, "state")}
	origin, seed := filepath.Join(r.dir, "origin.git"), filepath.Join(r.dir, "seed")
	for _, dir := range []string{p.state, seed} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	p.git(t, r.dir, "init", "--quiet", "--bare", "--initial-branch=main", origin)
	p.git(t, r.dir, "init", "--quiet", "--bare", "--initial-branch=trunk", p.tap)
	p.git(t, seed, "init", "--quiet", "--initial-branch=trunk")
	write(t, filepath.Join(seed, "Formula", "improvement-loop.rb"), "古いフォーミュラ\n", 0o644)
	p.git(t, seed, "add", ".")
	p.git(t, seed, "commit", "--quiet", "-m", "seed")
	p.git(t, seed, "push", "--quiet", p.tap, "trunk")
	write(t, filepath.Join(r.root, ".gitignore"), "/dist/\n", 0o644)
	p.git(t, r.root, "init", "--quiet", "--initial-branch=main")
	p.git(t, r.root, "add", ".")
	p.git(t, r.root, "commit", "--quiet", "-m", "release")
	p.git(t, r.root, "remote", "add", "origin", origin)
	p.git(t, r.root, "push", "--quiet", "origin", "main")

	p.env["FAKE_TAP"], p.env["FAKE_STATE"] = p.tap, p.state
	p.fake(t, "gh", `echo "gh $*" >>"$FAKE_LOG"
case "$1 $2" in
"repo clone")
	echo "$4" >"$FAKE_STATE/clone"
	git clone --quiet "$FAKE_TAP" "$4"
	;;
"release create")
	version=${3#v}
	git -C "$(cat "$FAKE_STATE/clone")" log -1 --format=%s >"$FAKE_STATE/tap-commit"
	git -C "$FAKE_TAP" log -1 --format=%s trunk >"$FAKE_STATE/tap-pushed"
	while [ $# -gt 0 ]; do
		case "$1" in
		--notes-file) cp "$2" "$FAKE_STATE/notes" ;;
		*.tar.gz)
			basename "$1" >>"$FAKE_STATE/assets"
			bsdtar -xzOf "$1" "improvement-loop/$version/LICENSE" >>"$FAKE_STATE/licenses"
			;;
		esac
		shift
	done
	[ -z "${FAKE_CREATE_FAIL:-}" ]
	;;
esac`)
	return p
}

func (p published) release(t *testing.T) result {
	t.Helper()
	return p.run(t, p.dir, filepath.Join(p.root, "packaging", "release"))
}

func (p published) pushed(t *testing.T) string {
	t.Helper()
	return p.git(t, p.tap, "show", "trunk:Formula/improvement-loop.rb")
}

func TestReleasePublishesTheChangelogSectionTheArchivesAndTheTap(t *testing.T) {
	t.Parallel()
	p := newPublished(t)
	head := p.git(t, p.root, "rev-parse", "HEAD")
	if got := p.release(t); got.code != 0 {
		t.Fatalf("版を出せない: %+v", got)
	}
	if got := read(t, filepath.Join(p.state, "notes")); strings.TrimSpace(got) != "## この版で変わること\n\n- 新しい事" {
		t.Errorf("本文が変更の記録の節でない: %q", got)
	}
	assets := read(t, filepath.Join(p.state, "assets"))
	for tag := range bottles {
		if !strings.Contains(assets, filepath.Base(p.archive(tag))+"\n") {
			t.Errorf("%s が付いていない: %q", tag, assets)
		}
	}
	calls := strings.Join(p.logged(), "\n")
	for _, want := range []string{"gh release create v" + skillsVersion + " -R sogengineer/improvement-loop-skills --target " + head +
		" --title " + skillsVersion + " ", " --latest ", "gh repo clone sogengineer/homebrew-tap "} {
		if !strings.Contains(calls, want) {
			t.Errorf("gh の呼び方に %q が無い:\n%s", want, calls)
		}
	}
	message := "improvement-loop " + skillsVersion
	if got := read(t, filepath.Join(p.state, "tap-commit")); strings.TrimSpace(got) != message {
		t.Errorf("Release より前に tap のコミットが無い: %q", got)
	}
	if got := read(t, filepath.Join(p.state, "tap-pushed")); strings.TrimSpace(got) != "seed" {
		t.Errorf("Release より前に tap を送った: %q", got)
	}
	if got := p.pushed(t); !strings.Contains(got, "class ImprovementLoop < Formula") {
		t.Errorf("tap のフォーミュラが新しくない: %q", got)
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
	if got := read(t, filepath.Join(p.state, "licenses")); got != strings.Repeat("自分のライセンス\n", len(bottles)) {
		t.Errorf("組んでいる間に書き換えた物が、配る物に入った: %q", got)
	}
}

func TestReleaseSignsTheTapCommitAsTheRepositoryDoes(t *testing.T) {
	t.Parallel()
	p := newPublished(t)
	p.git(t, p.root, "config", "user.name", "public")
	p.git(t, p.root, "config", "user.email", "public@example.com")
	for _, name := range []string{"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL"} {
		delete(p.env, name)
	}
	global := filepath.Join(p.dir, "gitconfig")
	write(t, global, "[user]\n\tname = private\n\temail = private@example.com\n", 0o644)
	p.env["GIT_CONFIG_GLOBAL"] = global
	if got := p.release(t); got.code != 0 {
		t.Fatalf("版を出せない: %+v", got)
	}
	if got := p.git(t, p.tap, "log", "-1", "--format=%an %ae %cn %ce", "trunk"); got != "public public@example.com public public@example.com" {
		t.Errorf("tap のコミットの作者が、このリポジトリの設定と違う: %q", got)
	}
}

func TestReleaseRefusesBeforeCreatingAnything(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		arrange func(*testing.T, published)
		message string
	}{
		"コミットしていない変更がある": {func(t *testing.T, p published) {
			write(t, filepath.Join(p.root, "新しいファイル"), "x", 0o644)
		}, "コミットしていない変更"},
		"HEAD が origin の main でない": {func(t *testing.T, p published) {
			p.git(t, p.root, "commit", "--quiet", "--allow-empty", "-m", "local")
		}, "origin/main と違う"},
		"前に出した tag が別のコミットに残っている": {func(t *testing.T, p published) {
			p.git(t, p.root, "commit", "--quiet", "--allow-empty", "-m", "前の Release")
			p.git(t, p.root, "push", "--quiet", "origin", "HEAD:refs/tags/v"+skillsVersion)
			p.git(t, p.root, "checkout", "--quiet", "-B", "main", "origin/main")
		}, "tag がもうある"},
		"変更の記録に節が無い": {func(t *testing.T, p published) {
			write(t, filepath.Join(p.root, "CHANGELOG.md"), "# 変更の記録\n\n## 1.0.0\n\n- 古い事\n", 0o644)
			p.git(t, p.root, "commit", "--quiet", "-am", "no section")
			p.git(t, p.root, "push", "--quiet", "origin", "main")
		}, "の節が無い"},
		"gh release create が失敗する": {func(_ *testing.T, p published) { p.env["FAKE_CREATE_FAIL"] = "yes" }, "tap は送っていない"},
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
			created := strings.Contains(strings.Join(p.logged(), "\n"), "release create")
			if created != (name == "gh release create が失敗する") {
				t.Errorf("gh release create の呼び方が違う: %q", p.logged())
			}
			if got := p.pushed(t); got != "古いフォーミュラ" {
				t.Errorf("tap を送った: %q", got)
			}
		})
	}
}

func TestReleaseKeepsTheTapCloneAndSaysHowToResendWhenThePushFails(t *testing.T) {
	t.Parallel()
	p := newPublished(t)
	write(t, filepath.Join(p.tap, "hooks", "pre-receive"), "#!/bin/sh\nexit 1\n", 0o755)
	got := p.release(t)
	clone := strings.TrimSpace(read(t, filepath.Join(p.state, "clone")))
	if got.code != 1 || !strings.Contains(got.errOut, `git -C "`+clone+`" push origin HEAD`) {
		t.Fatalf("1 と送り直す命令を期待する: %+v", got)
	}
	if message := p.git(t, clone, "log", "-1", "--format=%s"); message != "improvement-loop "+skillsVersion {
		t.Errorf("送り直す元が残っていない: %q", message)
	}
}
