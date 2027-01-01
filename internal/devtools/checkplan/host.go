//declscope:core

package checkplan

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/devtools/tlacheck/dockertarget"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
)

const (
	versionTimeout = 30 * time.Second
	toolTimeout    = 60 * time.Second
	chromeRecord   = "chrome-version"
	exitNotStarted = 127
)

// WHY: 家のフォルダが決まらないまま進むと置き場が作業ディレクトリの .cache になるので、誤りで返す
func chromeStateDir() (string, error) {
	base := os.Getenv("XDG_CACHE_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("版の控えの置き場（Chrome）を決められない: %w", err)
		}
		base = filepath.Join(home, ".cache")
	}
	return filepath.Join(base, "improvement-loop", "check-plan"), nil
}

func output(timeout time.Duration, name string, args ...string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var buf bytes.Buffer
	cmd := bounded.Command(ctx, name, args...)
	cmd.Stdout = &buf
	ok := cmd.Run() == nil
	return buf.String(), ok
}

func chromeVersion() (string, bool) {
	var bundled []string
	if home, err := os.UserHomeDir(); err == nil {
		bundled, _ = filepath.Glob(filepath.Join(home, "Library/Caches/ms-playwright/chromium-*/chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing")) // WHY: パターンが正しければ誤りは返らない（候補が無ければ空）
	}
	sort.Strings(bundled)
	for _, path := range append([]string{os.Getenv("CHROME_BIN"), "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "/usr/bin/google-chrome", "/usr/bin/chromium"}, bundled...) {
		if _, err := os.Stat(path); path == "" || err != nil {
			continue
		}
		out, ran := output(versionTimeout, path, "--version")
		if first := strings.TrimSpace(strings.Split(strings.TrimSpace(out), "\n")[0]); ran && first != "" {
			return first, true
		}
		return "", false
	}
	return "", false
}

func recordedChrome() (string, bool) {
	dir, err := chromeStateDir()
	if err != nil {
		return "", false
	}
	data, err := os.ReadFile(filepath.Join(dir, chromeRecord))
	text := strings.TrimSpace(string(data))
	return text, err == nil && text != ""
}

func recordChrome(version string) error {
	dir, err := chromeStateDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, chromeRecord), []byte(version+"\n"), 0o644)
}

// WHY: go env -w の値は環境変数に出ないので、Go が実際に使う値を聞く。GOGCCFLAGS のように毎回変わる値は入れない
var goResultEnv = []string{"go", "env", "-json", "GOFLAGS", "GOEXPERIMENT", "CGO_ENABLED", "GOOS", "GOARCH", "GOAMD64", "GOARM",
	"GOWORK", "GOTOOLCHAIN"}

func hostToolchain() func() []any {
	var once sync.Once
	var found []any
	return func() []any {
		once.Do(func() {
			for _, argv := range [][]string{{"node", "--version"}, {"corepack", "--version"}, {"go", "version"}, goResultEnv} {
				var version any
				if out, ok := output(toolTimeout, argv[0], argv[1:]...); ok && strings.TrimSpace(out) != "" {
					version = strings.Join(strings.Fields(out), " ")
				}
				found = append(found, []any{argv[0], version})
			}
		})
		return found
	}
}

func goSources(root string) func(packages ...string) ([]string, error) {
	return func(packages ...string) ([]string, error) {
		args := append([]string{"list", "-deps", "-f", `{{if not .Standard}}{{.Dir}}{{"\t"}}{{join .GoFiles ","}}{{"\t"}}{{join .EmbedFiles ","}}{{end}}`}, packages...)
		ctx, cancel := context.WithTimeout(context.Background(), toolTimeout)
		defer cancel()
		cmd := bounded.Command(ctx, "go", args...)
		cmd.Dir = root
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil {
			return nil, fmt.Errorf("go list: %w: %s", err, strings.TrimSpace(stderr.String()))
		}
		real, err := filepath.EvalSymlinks(root)
		if err != nil {
			return nil, err
		}
		found := map[string]bool{}
		for _, name := range []string{"go.mod", "go.sum"} {
			if _, statErr := os.Stat(filepath.Join(root, name)); statErr == nil {
				found[name] = true
			}
		}
		moduleFiles := len(found)
		for _, line := range strings.Split(stdout.String(), "\n") {
			parts := strings.Split(line, "\t")
			if len(parts) != 3 {
				continue
			}
			dir, evalErr := filepath.EvalSymlinks(parts[0])
			rel, relErr := filepath.Rel(real, dir)
			if evalErr != nil || relErr != nil || strings.HasPrefix(rel, "..") {
				continue
			}
			for _, name := range append(strings.Split(parts[1], ","), strings.Split(parts[2], ",")...) {
				if name != "" {
					found[filepath.ToSlash(filepath.Join(rel, name))] = true
				}
			}
		}
		if len(found) == moduleFiles {
			return nil, errors.New("go list が自分のモジュールのファイルを返さなかった")
		}
		return sortedKeys(found), nil
	}
}

// WHY: tune が無いと、孫に管を渡す試験が本番の待ち時間を実時間で待ち、全部通る検査が延びる
func commandRunner(root string, out, errs io.Writer, tune ...func(*bounded.Cmd)) func(c command, buildsImage bool) int {
	return func(c command, buildsImage bool) int {
		argv := append([]string(nil), c.Argv...)
		var env []string
		if buildsImage {
			tmp, err := os.MkdirTemp("", "check-plan-docker-")
			if err != nil {
				say(out, fmt.Sprintf("起動できない: %s", err))
				return exitNotStarted
			}
			defer func() { _ = os.RemoveAll(tmp) }() // WHY: 出力先の一時フォルダを消せなくても検査の結果は変えない
			target, problem := dockertarget.Resolve(dockertarget.Exec)
			if problem != "" {
				say(out, fmt.Sprintf("Docker の builder を決められない: %s", problem))
				return 1
			}
			replacer := strings.NewReplacer("{tmp}", tmp, "{context}", target.Context, "{builder}", target.Builder)
			for i := range argv {
				argv[i] = replacer.Replace(argv[i])
			}
			env = dockertarget.Environment()
		}
		say(out, fmt.Sprintf("$ (%s) %s", c.Cwd, strings.Join(argv, " ")))
		// WHY: 出力が管になるので、孫が管を持ったまま残ると待ち続ける
		cmd := bounded.Command(context.Background(), argv[0], argv[1:]...)
		cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = filepath.Join(root, c.Cwd), env, out, errs
		for _, f := range tune {
			f(cmd)
		}
		err := cmd.Run()
		var exit *exec.ExitError
		switch {
		case errors.As(err, &exit):
			return exit.ExitCode()
		case err != nil:
			say(out, fmt.Sprintf("起動できない: %s", err))
			return exitNotStarted
		}
		return 0
	}
}
