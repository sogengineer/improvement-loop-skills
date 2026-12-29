//declscope:core

package packaging

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const commit = "0123456789abcdef0123456789abcdef01234567"

// WHY: Go の対象と npm の os・cpu の呼び名を取り違えると、別の機械用の物が配られる
var platforms = map[string]struct{ goTarget, os, cpu string }{
	"darwin-arm64": {"darwin-arm64", "darwin", "arm64"},
	"darwin-x64":   {"darwin-amd64", "darwin", "x64"},
	"linux-arm64":  {"linux-arm64", "linux", "arm64"},
	"linux-x64":    {"linux-amd64", "linux", "x64"},
}

type repository struct {
	*machine
	root, dist string
}

func newRepository(t *testing.T) repository {
	t.Helper()
	if _, err := exec.LookPath("bsdtar"); err != nil {
		t.Skip("bsdtar が無いので飛ばす（パッケージの組み立ては Mac で流す）")
	}
	m := newMachine(t)
	root := filepath.Join(m.dir, "repo")
	for _, name := range []string{"build", "loopctl-setup", "release", "npm/loopctl"} {
		body, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		script(t, filepath.Join(root, "packaging", name), string(body))
	}
	write(t, filepath.Join(root, "packaging", "npm", "README.md"), read(t, filepath.Join("npm", "README.md")), 0o600)
	write(t, filepath.Join(root, ".claude-plugin", "plugin.json"), manifest(skillsVersion), 0o644)
	write(t, filepath.Join(root, "plugins", "improvement-loop-guards", ".claude-plugin", "plugin.json"), manifest(guardsVersion), 0o644)
	write(t, filepath.Join(root, "LICENSE"), "自分のライセンス\n", 0o600)
	write(t, filepath.Join(root, "apps", "desktop", "icon", "app.icns"), "icon", 0o600)
	write(t, filepath.Join(root, "CHANGELOG.md"), "# 変更の記録\n\n## "+skillsVersion+"\n\n### この版で変わること\n\n- 新しい事\n\n## 1.0.0\n\n- 古い事\n", 0o644)

	screen, goroot, module := filepath.Join(m.dir, "screen"), filepath.Join(m.dir, "goroot"), filepath.Join(m.dir, "module")
	write(t, filepath.Join(screen, "index.html"), "<html></html>", 0o400)
	write(t, filepath.Join(screen, "THIRD-PARTY-LICENSES.txt"), "画面のライセンス", 0o600)
	if err := os.MkdirAll(filepath.Join(screen, "空"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(goroot, "LICENSE"), "Go のライセンス\n", 0o444)
	write(t, filepath.Join(module, "LICENSE"), "ライブラリのライセンス\n", 0o444)
	m.env["FAKE_SCREEN"], m.env["FAKE_GOROOT"], m.env["FAKE_MODULE"] = screen, goroot, module
	for _, name := range []string{"index.html", "手元で増えたファイル"} {
		write(t, filepath.Join(m.home, ".cache", "screen", name), "前に組んだ画面の控え", 0o600)
	}
	m.fake(t, "go", `echo "go ${GOOS:-}/${GOARCH:-} $*" >>"$FAKE_LOG"
case "$1" in
run)
	[ -z "${FAKE_EDIT:-}" ] || echo 組んでいる間の書き換え >"$FAKE_EDIT"
	cache=${XDG_CACHE_HOME:-$HOME/.cache}
	[ -f "$cache/screen/index.html" ] || { mkdir -p "$cache" && cp -R "$FAKE_SCREEN" "$cache/screen"; }
	echo "$cache/screen"
	;;
env) echo "$FAKE_GOROOT" ;;
list)
	printf 'github.com/sogengineer/improvement-loop-skills\t/x\n\nexample.com/lib\t%s\n' "$FAKE_MODULE"
	;;
build)
	[ "$GOOS" = "${FAKE_BUILD_FAIL:-}" ] && exit 1
	while [ "$1" != -o ]; do shift; done
	printf '#!/bin/sh\n# %s-%s %s %s\nexit 0\n' "$GOOS" "$GOARCH" "${PWD##*/}" "$3" >"$2"
	chmod 700 "$2"
	;;
esac`)
	m.fake(t, "codesign", `for last; do :; done
mkdir -p "$last/Contents/_CodeSignature"
echo sign >"$last/Contents/_CodeSignature/CodeResources"`)
	return repository{machine: m, root: root, dist: filepath.Join(root, "dist")}
}

func (r repository) build(t *testing.T, args ...string) result {
	t.Helper()
	return r.run(t, r.dir, filepath.Join(r.root, "packaging", "build"), args...)
}

func (r repository) buildCommit(t *testing.T) {
	t.Helper()
	if got := r.build(t, r.dist, commit); got.code != 0 {
		t.Fatalf("組み立てが落ちた: %+v", got)
	}
}

func (r repository) archive(npmVersion string) string {
	return filepath.Join(r.dist, "improvement-loop-"+npmVersion+".tgz")
}

func (r repository) content(t *testing.T, npmVersion, name string) string {
	t.Helper()
	got := r.run(t, r.dir, "bsdtar", "-xzOf", r.archive(npmVersion), "package/"+name)
	if got.code != 0 {
		t.Fatalf("%s の %s を読めない: %+v", npmVersion, name, got)
	}
	return got.out
}

func (r repository) packageJSON(t *testing.T, npmVersion string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(r.content(t, npmVersion, "package.json")), &out); err != nil {
		t.Fatalf("%s の package.json が JSON でない: %v", npmVersion, err)
	}
	return out
}

func entries(t *testing.T, path string) map[string]*tar.Header {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := file.Close(); err != nil {
			t.Error(err)
		}
	}()
	zipped, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	reader := tar.NewReader(zipped)
	out := map[string]*tar.Header{}
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		out[strings.TrimSuffix(header.Name, "/")] = header
	}
}

func layout(os string) []string {
	files := []string{"LICENSE", "bin/loopctl", "bin/loopctl-setup", "libexec/guards-version", "libexec/version",
		"licenses/example.com/lib/LICENSE", "licenses/go/LICENSE", "package.json"}
	if os == "darwin" {
		for _, name := range []string{"Info.plist", "MacOS/loop-board", "Resources/app.icns", "Resources/screen/index.html",
			"Resources/screen/THIRD-PARTY-LICENSES.txt", "_CodeSignature/CodeResources"} {
			files = append(files, appName+"/Contents/"+name)
		}
	}
	slices.Sort(files)
	return files
}

func expectEntries(t *testing.T, r repository, npmVersion string, want []string) {
	t.Helper()
	var files []string
	dirs, parents := []string{}, map[string]bool{}
	for name, h := range entries(t, r.archive(npmVersion)) {
		if h.Uname != "root" || h.Gname != "wheel" || h.Uid != 0 || h.Gid != 0 {
			t.Errorf("%s %s: 持ち主が %s(%d):%s(%d)", npmVersion, name, h.Uname, h.Uid, h.Gname, h.Gid)
		}
		if strings.HasPrefix(filepath.Base(name), "._") {
			t.Errorf("%s: 付加の情報のファイル %s", npmVersion, name)
		}
		if name != "package" && !strings.HasPrefix(name, "package/") {
			t.Errorf("%s: 頭のフォルダが package でない: %s", npmVersion, name)
		}
		parents[filepath.Dir(name)] = true
		mode := int64(0o644)
		if h.Typeflag == tar.TypeDir {
			dirs, mode = append(dirs, name), 0o755
		} else {
			rel := strings.TrimPrefix(name, "package/")
			files = append(files, rel)
			if strings.HasPrefix(rel, "bin/") || strings.Contains(rel, "/MacOS/") {
				mode = 0o755
			}
		}
		if h.Mode&0o7777 != mode {
			t.Errorf("%s %s: 権限が %o。%o を期待する", npmVersion, name, h.Mode, mode)
		}
	}
	slices.Sort(files)
	if !slices.Equal(files, want) {
		t.Errorf("%s の並びが違う: %q", npmVersion, files)
	}
	for _, dir := range dirs {
		if !parents[dir] {
			t.Errorf("%s: 空のフォルダ %s", npmVersion, dir)
		}
	}
}

func commonFields(npmVersion, head string) map[string]any {
	return map[string]any{
		"name":        "improvement-loop",
		"version":     npmVersion,
		"description": "Claude Code skills that turn the problems you leave into draft pull requests, unattended: pick, verify, build, and open the PR with evidence.",
		"license":     "MIT",
		"homepage":    "https://github.com/sogengineer/improvement-loop-skills#readme",
		"repository":  map[string]any{"type": "git", "url": "git+https://github.com/sogengineer/improvement-loop-skills.git"},
		"gitHead":     head,
	}
}

func TestBuildMakesTheEntryPackageAndOnePackagePerPlatform(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	r.buildCommit(t)

	left, err := os.ReadDir(r.dist)
	if err != nil {
		t.Fatal(err)
	}
	made := make([]string, 0, len(left))
	for _, entry := range left {
		made = append(made, filepath.Join(r.dist, entry.Name()))
	}
	want := make([]string, 0, len(platforms)+1)
	want = append(want, r.archive(skillsVersion))
	optional := map[string]any{}
	for name, p := range platforms {
		npmVersion := skillsVersion + "-" + name
		want = append(want, r.archive(npmVersion))
		expectEntries(t, r, npmVersion, layout(p.os))
		fields := commonFields(npmVersion, commit)
		fields["os"], fields["cpu"] = []any{p.os}, []any{p.cpu}
		got := r.packageJSON(t, npmVersion)
		if !reflect.DeepEqual(got, fields) {
			t.Errorf("%s の package.json が違う: %v", name, got)
		}
		optional["improvement-loop-"+name] = "npm:improvement-loop@" + got["version"].(string)

		programs := map[string]string{"bin/loopctl": "repo ./cmd/loopctl"}
		if p.os == "darwin" {
			programs[appName+"/Contents/MacOS/loop-board"] = "desktop ."
		}
		for file, source := range programs {
			if got := r.content(t, npmVersion, file); !strings.Contains(got, "# "+p.goTarget+" "+source+"\n") {
				t.Errorf("%s の %s が、%s 用に %s から組んだ物でない: %q", name, file, p.goTarget, source, got)
			}
		}
	}
	slices.Sort(made)
	slices.Sort(want)
	if !slices.Equal(made, want) {
		t.Errorf("出した物が違う: %q", made)
	}

	expectEntries(t, r, skillsVersion, []string{"LICENSE", "README.md", "bin/loopctl", "package.json"})
	fields := commonFields(skillsVersion, commit)
	fields["bin"] = map[string]any{"loopctl": "bin/loopctl"}
	fields["os"] = []any{"darwin", "linux"}
	fields["optionalDependencies"] = optional
	if got := r.packageJSON(t, skillsVersion); !reflect.DeepEqual(got, fields) {
		t.Errorf("本体の package.json が違う: %v", got)
	}
	for file, source := range map[string]string{"bin/loopctl": filepath.Join("npm", "loopctl"), "README.md": filepath.Join("npm", "README.md")} {
		if got := r.content(t, skillsVersion, file); got != read(t, source) {
			t.Errorf("本体の %s が %s と違う: %q", file, source, got)
		}
	}

	calls := strings.Join(r.logged(), "\n")
	for _, want := range []string{"-X main.version=" + skillsVersion + " -X main.loopctlVersion=" + guardsVersion,
		"go darwin/amd64 build -tags purego,production", "go linux/arm64 list -deps"} {
		if !strings.Contains(calls, want) {
			t.Errorf("go の呼び方に %q が無い:\n%s", want, calls)
		}
	}
	if strings.Count(calls, "board --screen") != 1 {
		t.Errorf("画面の組み立ては1回だけ:\n%s", calls)
	}
}

func TestBuildWritesTheHeadOfTheRepositoryWhenNoCommitIsGiven(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	for _, args := range [][]string{{"init", "--quiet"}, {"add", "."}, {"commit", "--quiet", "-m", "x"}} {
		if got := r.run(t, r.root, "git", args...); got.code != 0 {
			t.Fatalf("git %v: %+v", args, got)
		}
	}
	head := strings.TrimSpace(r.run(t, r.root, "git", "rev-parse", "HEAD").out)
	if got := r.build(t); got.code != 0 {
		t.Fatalf("組み立てが落ちた: %+v", got)
	}
	if got := r.packageJSON(t, skillsVersion)["gitHead"]; got != head || len(head) != 40 {
		t.Errorf("gitHead が HEAD でない: %v %q", got, head)
	}
}

func TestBuildLeavesNothingBehindWhenItFails(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		arrange func(*testing.T, repository)
		commit  string
		message string
	}{
		"組めない対象がある": {func(_ *testing.T, r repository) { r.env["FAKE_BUILD_FAIL"] = "linux" }, commit, "loopctl を組めない"},
		"ライセンスの文が無いモジュール": {func(t *testing.T, r repository) {
			if err := os.Remove(filepath.Join(r.env["FAKE_MODULE"], "LICENSE")); err != nil {
				t.Fatal(err)
			}
		}, commit, "example.com/lib"},
		"Mac でない":    {func(_ *testing.T, r repository) { r.env["FAKE_OS"] = "Linux" }, commit, "Mac で流す"},
		"コミットが短い":    {func(*testing.T, repository) {}, "0123abc", "40桁"},
		"コミットが名前":    {func(*testing.T, repository) {}, "HEAD", "40桁"},
		"コミットが分からない": {nil, "", "2つ目の引数"},
	}
	for name, c := range cases {
		name, c := name, c
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newRepository(t)
			var args []string
			if c.arrange != nil {
				c.arrange(t, r)
				args = []string{r.dist, c.commit}
			}
			got := r.build(t, args...)
			if got.code != 1 || !strings.Contains(got.errOut, c.message) {
				t.Errorf("1 と %q を期待する: %+v", c.message, got)
			}
			if _, err := os.Stat(r.dist); err == nil {
				t.Error("出す先に半端な物が残った")
			}
			if left, err := os.ReadDir(r.tmp); err != nil || len(left) != 0 {
				t.Errorf("一時のフォルダが残った: %v %v", left, err)
			}
		})
	}
}

func TestTheSetupInABuiltPackageRuns(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	r.buildCommit(t)
	installedAt := filepath.Join(r.dir, "node_modules", "improvement-loop-darwin-arm64")
	if err := os.MkdirAll(installedAt, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := r.run(t, installedAt, "bsdtar", "-xzf", r.archive(skillsVersion+"-darwin-arm64")); got.code != 0 {
		t.Fatalf("開けない: %+v", got)
	}
	r.fakeClaude(t)
	r.fakePgrep(t)
	if got := r.run(t, r.dir, filepath.Join(installedAt, "package", "bin", "loopctl-setup")); got.code != 0 {
		t.Fatalf("組み立てた中の loopctl-setup が落ちた: %+v", got)
	}
	if got := read(t, filepath.Join(r.binHome, guardsVersion, "loopctl")); !strings.Contains(got, "darwin-arm64") {
		t.Errorf("組み立てた loopctl が置かれていない: %q", got)
	}
	if _, err := os.Stat(filepath.Join(r.home, "Applications", appName, "Contents", "Info.plist")); err != nil {
		t.Error(err)
	}
}
