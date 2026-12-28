//declscope:core

package packaging

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// WHY: Homebrew の呼び名と Go の対象を取り違えると、別の機械用の物が配られる
var bottles = map[string]string{"arm64_ventura": "darwin-arm64", "ventura": "darwin-amd64", "arm64_linux": "linux-arm64", "x86_64_linux": "linux-amd64"}

type repository struct {
	*machine
	root, dist string
}

func newRepository(t *testing.T) repository {
	t.Helper()
	for _, tool := range []string{"bsdtar", "shasum"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s が無いので飛ばす（パッケージの組み立ては Mac で流す）", tool)
		}
	}
	m := newMachine(t)
	root := filepath.Join(m.dir, "repo")
	for _, name := range []string{"build", "loopctl-setup", "release"} {
		body, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		script(t, filepath.Join(root, "packaging", name), string(body))
	}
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
	m.fake(t, "go", `echo "go ${GOOS:-}/${GOARCH:-} $*" >>"$FAKE_LOG"
case "$1" in
run)
	[ -z "${FAKE_EDIT:-}" ] || echo 組んでいる間の書き換え >"$FAKE_EDIT"
	echo "$FAKE_SCREEN"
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

func (r repository) build(t *testing.T) result {
	t.Helper()
	return r.run(t, r.dir, filepath.Join(r.root, "packaging", "build"))
}

func (r repository) archive(tag string) string {
	return filepath.Join(r.dist, "improvement-loop-"+skillsVersion+"."+tag+".bottle.tar.gz")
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

func layout(target string) []string {
	files := []string{"LICENSE", "bin/loopctl", "bin/loopctl-setup", "libexec/guards-version", "libexec/version",
		"licenses/example.com/lib/LICENSE", "licenses/go/LICENSE"}
	if strings.HasPrefix(target, "darwin-") {
		for _, name := range []string{"Info.plist", "MacOS/loop-board", "Resources/app.icns", "Resources/screen/index.html",
			"Resources/screen/THIRD-PARTY-LICENSES.txt", "_CodeSignature/CodeResources"} {
			files = append(files, appName+"/Contents/"+name)
		}
	}
	slices.Sort(files)
	return files
}

func expectArchive(t *testing.T, r repository, tag, target string) {
	t.Helper()
	top := "improvement-loop/" + skillsVersion
	programs := map[string]string{"bin/loopctl": "repo ./cmd/loopctl"}
	if strings.HasPrefix(target, "darwin-") {
		programs[appName+"/Contents/MacOS/loop-board"] = "desktop ."
	}
	for name, source := range programs {
		if got := r.run(t, r.dir, "bsdtar", "-xzOf", r.archive(tag), top+"/"+name); !strings.Contains(got.out, "# "+target+" "+source+"\n") {
			t.Errorf("%s の %s が、%s 用に %s から組んだ物でない: %+v", tag, name, target, source, got)
		}
	}
	var files []string
	dirs, parents := []string{}, map[string]bool{}
	for name, h := range entries(t, r.archive(tag)) {
		if h.Uname != "root" || h.Gname != "wheel" || h.Uid != 0 || h.Gid != 0 {
			t.Errorf("%s %s: 持ち主が %s(%d):%s(%d)", tag, name, h.Uname, h.Uid, h.Gname, h.Gid)
		}
		if strings.HasPrefix(filepath.Base(name), "._") {
			t.Errorf("%s: 付加の情報のファイル %s", tag, name)
		}
		parents[filepath.Dir(name)] = true
		want := int64(0o644)
		if h.Typeflag == tar.TypeDir {
			dirs, want = append(dirs, name), 0o755
		} else {
			rel := strings.TrimPrefix(name, top+"/")
			files = append(files, rel)
			if strings.HasPrefix(rel, "bin/") || strings.Contains(rel, "/MacOS/") {
				want = 0o755
			}
		}
		if h.Mode&0o7777 != want {
			t.Errorf("%s %s: 権限が %o。%o を期待する", tag, name, h.Mode, want)
		}
	}
	slices.Sort(files)
	if !slices.Equal(files, layout(target)) {
		t.Errorf("%s の並びが違う: %q", tag, files)
	}
	for _, dir := range dirs {
		if !parents[dir] {
			t.Errorf("%s: 空のフォルダ %s", tag, dir)
		}
	}
}

func TestBuildMakesFourBottlesAndAFormulaThatMatchesThem(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	if got := r.build(t); got.code != 0 {
		t.Fatalf("組み立てが落ちた: %+v", got)
	}
	formula := read(t, filepath.Join(r.dist, "improvement-loop.rb"))
	base := "https://github.com/sogengineer/improvement-loop-skills/releases/download/v" + skillsVersion
	for tag, target := range bottles {
		expectArchive(t, r, tag, target)
		sum := fmt.Sprintf("%x", sha256.Sum256([]byte(read(t, r.archive(tag)))))
		bottle := regexp.MustCompile(`cellar: :any_skip_relocation, ` + tag + `: +"` + sum + `"`)
		source := fmt.Sprintf("url \"%s/%s\"\n      sha256 \"%s\"", base, filepath.Base(r.archive(tag)), sum)
		if !bottle.MatchString(formula) || !strings.Contains(formula, source) {
			t.Errorf("フォーミュラの bottle か url が %s と合わない:\n%s", tag, formula)
		}
	}
	for _, want := range []string{"root_url \"" + base + "\"\n", `prefix.install Dir["#{version}/*"]`, `shell_output("#{bin}/loopctl 2>&1", 2)`} {
		if !strings.Contains(formula, want) {
			t.Errorf("フォーミュラに %q が無い:\n%s", want, formula)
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

func TestBuildLeavesNothingBehindWhenItFails(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		arrange func(*testing.T, repository)
		message string
	}{
		"組めない対象がある": {func(_ *testing.T, r repository) { r.env["FAKE_BUILD_FAIL"] = "linux" }, "loopctl を組めない"},
		"ライセンスの文が無いモジュール": {func(t *testing.T, r repository) {
			if err := os.Remove(filepath.Join(r.env["FAKE_MODULE"], "LICENSE")); err != nil {
				t.Fatal(err)
			}
		}, "example.com/lib"},
		"Mac でない": {func(_ *testing.T, r repository) { r.env["FAKE_OS"] = "Linux" }, "Mac で流す"},
	}
	for name, c := range cases {
		name, c := name, c
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newRepository(t)
			c.arrange(t, r)
			got := r.build(t)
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
	if got := r.build(t); got.code != 0 {
		t.Fatalf("組み立てが落ちた: %+v", got)
	}
	cellar := filepath.Join(r.dir, "cellar")
	if err := os.MkdirAll(cellar, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := r.run(t, cellar, "bsdtar", "-xzf", r.archive("arm64_ventura")); got.code != 0 {
		t.Fatalf("開けない: %+v", got)
	}
	command := filepath.Join(r.dir, "brew", "bin", "loopctl-setup")
	link(t, filepath.Join(cellar, "improvement-loop", skillsVersion, "bin", "loopctl-setup"), command)
	r.fakeClaude(t)
	r.fakePgrep(t)
	if got := r.run(t, r.dir, command); got.code != 0 {
		t.Fatalf("組み立てた中の loopctl-setup が落ちた: %+v", got)
	}
	if got := read(t, filepath.Join(r.binHome, guardsVersion, "loopctl")); !strings.Contains(got, "darwin-arm64") {
		t.Errorf("組み立てた loopctl が置かれていない: %q", got)
	}
	if _, err := os.Stat(filepath.Join(r.home, "Applications", appName, "Contents", "Info.plist")); err != nil {
		t.Error(err)
	}
}
