//declscope:core

package packaging

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const (
	skillsVersion = "1.2.3"
	guardsVersion = "0.4.5"
)

var shared = struct {
	sync.Mutex
	dir   string
	files map[string]string
}{files: map[string]string{}}

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "packaging-scripts")
	if err != nil {
		panic(err)
	}
	shared.dir = dir
	code := m.Run()
	if err := os.RemoveAll(dir); err != nil {
		panic(err)
	}
	os.Exit(code)
}

// WHY: macOS は新しい実行ファイルを初めて起こす時が遅いので、同じ中身は1つを使い回す
func script(t *testing.T, path, body string) {
	t.Helper()
	shared.Lock()
	defer shared.Unlock()
	source, ok := shared.files[body]
	if !ok {
		source = filepath.Join(shared.dir, strconv.Itoa(len(shared.files)))
		write(t, source, body, 0o755)
		shared.files[body] = source
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if err := os.Link(source, path); err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(data)
}

func realDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func link(t *testing.T, target, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

func manifest(version string) string { return `{"name": "x", "version": "` + version + `"}` + "\n" }

type machine struct {
	dir, home, binHome, config, tmp, log, fakes string
	env                                         map[string]string
}

// WHY: os.Environ を引き継ぐと、試験が本物の claude・gh やホームに触れる
func newMachine(t *testing.T) *machine {
	t.Helper()
	dir := realDir(t)
	m := &machine{dir: dir, home: filepath.Join(dir, "home"), binHome: filepath.Join(dir, "bin-home"),
		config: filepath.Join(dir, "claude-config"), tmp: filepath.Join(dir, "tmp"), log: filepath.Join(dir, "log"),
		fakes: filepath.Join(dir, "fakes"), env: map[string]string{}}
	for _, d := range []string{m.home, m.tmp, m.fakes} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{"HOME": m.home, "LOOP_BIN_HOME": m.binHome, "CLAUDE_CONFIG_DIR": m.config,
		"XDG_DATA_HOME": filepath.Join(dir, "data"), "TMPDIR": m.tmp, "LANG": "en_US.UTF-8", "FAKE_LOG": m.log, "FAKE_OS": "Darwin",
		"GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1", "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.com",
		"GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.com"} {
		m.env[name] = body
	}
	m.fake(t, "uname", `echo "$FAKE_OS"`)
	return m
}

func (m *machine) fake(t *testing.T, name, body string) {
	t.Helper()
	script(t, filepath.Join(m.fakes, name), "#!/bin/sh\n"+body+"\n")
}

type result struct {
	out, errOut string
	code        int
}

func (m *machine) run(t *testing.T, dir, name string, args ...string) result {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + m.fakes + ":/usr/bin:/bin"}
	for key, value := range m.env {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	// WHY: パイプで渡すと、スクリプトの中で命令の入出力をつなぎ替えても見分けられない
	in, out := m.stream(t, "標準入力の行\n"), m.stream(t, "")
	var errOut strings.Builder
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, &errOut
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return result{read(t, out.Name()), errOut.String(), 0}
	case errors.As(err, &exit):
		return result{read(t, out.Name()), errOut.String(), exit.ExitCode()}
	}
	t.Fatal(err)
	return result{}
}

func (m *machine) stream(t *testing.T, content string) *os.File {
	t.Helper()
	file, err := os.CreateTemp(m.dir, "stream-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := file.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err := file.WriteString(content); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	return file
}

func (m *machine) logged() []string {
	data, err := os.ReadFile(m.log)
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

func (m *machine) fakeClaude(t *testing.T) {
	t.Helper()
	m.env["FAKE_GUARDS"], m.env["FAKE_SKILLS"] = guardsVersion, skillsVersion
	m.fake(t, "claude", `if read -r line; then echo "claude が標準入力を読めた" >>"$FAKE_LOG"; fi
echo "claude $*" >>"$FAKE_LOG"
case "$*" in *"${FAKE_FAIL:-失敗させない}"*) exit 1 ;; esac
if [ "$*" = "plugin marketplace update improvement-loop-skills" ]; then
	copy="$CLAUDE_CONFIG_DIR/plugins/marketplaces/improvement-loop-skills"
	mkdir -p "$copy/.claude-plugin" "$copy/plugins/improvement-loop-guards/.claude-plugin"
	echo "{\"version\": \"$FAKE_SKILLS\"}" >"$copy/.claude-plugin/plugin.json"
	echo "{\"version\": \"$FAKE_GUARDS\"}" >"$copy/plugins/improvement-loop-guards/.claude-plugin/plugin.json"
fi`)
}

// WHY: 本物の pgrep は、この機械で動いているランナーを見つけて試験を落とす
func (m *machine) fakePgrep(t *testing.T) {
	t.Helper()
	m.fake(t, "pgrep", `if [ "$1" = -fl ]; then
	printf '%s\n' "${FAKE_PS:-1 sleep 1}" | grep -E -- "$2"
else
	[ -n "${FAKE_APP_OPEN:-}" ]
fi`)
}
