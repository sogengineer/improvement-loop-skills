//declscope:core

package agentsettings

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/guards"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
)

const (
	cliTimeout     = 180 * time.Second
	changeAttempts = 5
	lockPolls      = 300
	lockInterval   = 100 * time.Millisecond
	scratchPrefix  = "improvement-loop-settings."
	lockName       = "improvement-loop-settings.lock"
	failedCode     = -1
)

var (
	errLockTimeout   = message.Errorf("ロックを待ち切れない", "Timed out waiting for the lock")
	errTracked       = message.Errorf("git が追跡している", "git is tracking it")
	errNotExcluded   = message.Errorf("git が除外しない", "git does not exclude it")
	errDuplicateKeys = message.Errorf("同じ鍵が2回ある", "The same key appears twice")
	errGaveUp        = message.Errorf("ほかの書き手が書き換え続けた", "Another writer kept rewriting it")
)

func refuse(kind error, detail message.Text) error {
	return message.Errorf("%s: %w", "%s: %w", detail, kind)
}

type gateway struct {
	claude       string
	polls        int
	pollInterval time.Duration
}

func New(claude string) guards.AgentSettings {
	return gateway{claude: claude, polls: lockPolls, pollInterval: lockInterval}
}

// WHY: 親の git の場所の変数（git rev-parse --local-env-vars の一覧）を外す。残すと cwd でない別のリポジトリを指しうる
func childEnv() []string {
	var out []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if localGitVar(name) {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// WHY: git のフックの中などで打つと、今いるフォルダでなく、変数の指す別のリポジトリを読み書きする
func UnsetGitLocation() {
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); localGitVar(name) {
			_ = os.Unsetenv(name) // WHY: 失敗するのは名が空のときだけで、一覧に空の名は無い
		}
	}
}

func localGitVar(name string) bool {
	switch name {
	case "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_CONFIG", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT", "GIT_OBJECT_DIRECTORY",
		"GIT_DIR", "GIT_WORK_TREE", "GIT_IMPLICIT_WORK_TREE", "GIT_GRAFT_FILE", "GIT_INDEX_FILE", "GIT_NO_REPLACE_OBJECTS",
		"GIT_REPLACE_REF_BASE", "GIT_PREFIX", "GIT_SHALLOW_FILE", "GIT_COMMON_DIR":
		return true
	}
	return strings.HasPrefix(name, "GIT_CONFIG_KEY_") || strings.HasPrefix(name, "GIT_CONFIG_VALUE_")
}

// WHY: 標準入力を閉じて起こす（確認を待って止まらないため）。起こせない・時間切れは -1
func run(cwd string, argv ...string) (int, string, string, message.Text) {
	ctx, cancel := context.WithTimeout(context.Background(), cliTimeout)
	defer cancel()
	cmd := bounded.Command(ctx, argv[0], argv[1:]...)
	cmd.Dir, cmd.Env = cwd, childEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0, stdout.String(), stderr.String(), message.New("", "")
	case ctx.Err() != nil:
		return failedCode, "", "", message.New("時間切れ: %s", "Timed out: %s", strings.Join(argv, " "))
	case errors.As(err, &exit):
		return exit.ExitCode(), stdout.String(), stderr.String(), message.New("", "")
	}
	return failedCode, "", "", message.New("起動できない: %v", "Cannot start: %v", err)
}

func (g gateway) MainRoot(project string) (string, bool) {
	if info, err := os.Stat(project); err != nil || !info.IsDir() {
		return "", false
	}
	code, out, _, _ := run(project, "git", "-C", project, "rev-parse", "--path-format=absolute", "--git-common-dir")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	common := strings.TrimRight(lines[len(lines)-1], "/")
	if code != 0 || filepath.Base(common) != ".git" {
		return "", false
	}
	return filepath.Dir(common), true
}

func release(f *os.File) {
	_ = f.Close() // WHY: 閉じる誤りは、読み書きの結果に関わらない
}

func discard(path string) {
	_ = os.Remove(path) // WHY: 置き換えた後は消す物が無く、消せなくても書いた結果は変わらない
}

func rawOf(path string) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return raw, err
}

func (g gateway) ReadSettings(path string) (map[string]any, error) {
	raw, err := rawOf(path)
	if err != nil {
		return nil, err
	}
	return parse(raw, path)
}

// WHY: エンジンどうしを1つずつにするロック（OS のロック。持ち主が死ねば外れる）。待ちに上限があり、超えたら失敗にして知らせる（持ったまま止まった物を待ち続けない）
func (g gateway) lock(scratch string) (*os.File, error) {
	path := filepath.Join(scratch, lockName)
	for i := 0; i < g.polls; i++ {
		f, err := oslock.TryLock(path)
		if err == nil {
			return f, nil
		}
		if !errors.Is(err, oslock.ErrLockHeld) {
			return nil, err
		}
		clock.Sleep(g.pollInterval)
	}
	return nil, refuse(errLockTimeout, message.New("%s のロックを %g 秒待っても取れない（ほかのエンジンが書いている・持ったまま止まった。そのエンジンを止めてから流し直す）",
		"Could not get the lock on %s after %g seconds (another engine is writing, or stopped while holding it; stop that engine and run again)", path, float64(g.polls)*g.pollInterval.Seconds()))
}

func atPath(path string, err error) error {
	return message.Errorf("%s: %w", "%s: %w", path, err)
}

func (g gateway) WithFreshRead(path, scratch string, act func(map[string]any)) error {
	f, err := g.lock(scratch)
	if err != nil {
		return atPath(path, err)
	}
	defer release(f)
	raw, err := rawOf(path)
	if err != nil {
		return atPath(path, err)
	}
	data, err := parse(raw, path)
	if err != nil {
		return err
	}
	act(data)
	return nil
}

func (g gateway) ChangeSettings(path, scratch string, change func(map[string]any) map[string]any) error {
	f, err := g.lock(scratch)
	if err != nil {
		return atPath(path, err)
	}
	defer release(f)
	for i := 0; i < changeAttempts; i++ {
		before, err := rawOf(path)
		if err != nil {
			return atPath(path, err)
		}
		data, err := parse(before, path)
		if err != nil {
			return err
		}
		after := change(data)
		if after == nil {
			return nil
		}
		done, err := replace(path, scratch, before, after)
		if err != nil {
			return atPath(path, err)
		}
		if done {
			return nil
		}
	}
	return refuse(errGaveUp, message.New("%s: 書く間にほかの書き手が書き換え続けた（%d 回）", "%s: another writer kept rewriting it while writing (%d times)", path, changeAttempts))
}

// WHY: 直前に読んだ中身と比べずに置き換えると、CLI の確かめの間に足された項目が消える
func replace(path, scratch string, before []byte, after map[string]any) (bool, error) {
	body, err := encode(after)
	if err != nil {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	tmp, err := os.CreateTemp(scratch, scratchPrefix+"*.json")
	if err != nil {
		return false, err
	}
	defer discard(tmp.Name())
	_, werr := tmp.Write(body)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return false, werr
	}
	now, err := rawOf(path)
	if err != nil || !bytes.Equal(now, before) || (now == nil) != (before == nil) {
		return false, err
	}
	return true, os.Rename(tmp.Name(), path)
}

func (g gateway) KeepOutOfGit(root, relative string) error {
	code, _, errOut, failure := run(root, "git", "-C", root, "ls-files", "--error-unmatch", "--", relative)
	if code == 0 {
		return refuse(errTracked, message.New("%s を git が追跡している（git rm --cached で外すかを人が決めてから流し直す）",
			"git is tracking %s (decide whether to remove it with git rm --cached, then run again)", relative))
	}
	if code != 1 {
		return message.Errorf("%s を git が追跡しているか分からない: %s%s", "Cannot tell whether git is tracking %s: %s%s", relative, strings.TrimSpace(errOut), failure)
	}
	exclude := filepath.Join(root, ".git", "info", "exclude")
	if err := appendExclude(exclude, "/"+filepath.ToSlash(relative)); err != nil {
		return atPath(exclude, err)
	}
	code, _, errOut, failure = run(root, "git", "-C", root, "check-ignore", "-q", "--", relative)
	if code == 1 {
		return refuse(errNotExcluded, message.New("%s に除外を足したが、git は %s を除外しない（.gitignore や exclude の後の ! の行が取り消している。その行を人が直してから流し直す）",
			"Added an exclude to %s, but git does not exclude %s (a later ! line in .gitignore or exclude cancels it; fix that line, then run again)", exclude, relative))
	}
	if code != 0 {
		return message.Errorf("%s を git が除外するか分からない: %s%s", "Cannot tell whether git excludes %s: %s%s", relative, strings.TrimSpace(errOut), failure)
	}
	return nil
}

// WHY: 除外のファイルはバイトのまま読んで足す（UTF-8 でない字があっても壊さない）。行が既にあれば足さない
func appendExclude(path, line string) error {
	raw, err := rawOf(path)
	if err != nil {
		return err
	}
	for _, have := range bytes.Split(raw, []byte("\n")) {
		if string(have) == line {
			return nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	lead := ""
	if len(raw) > 0 && raw[len(raw)-1] != '\n' {
		lead = "\n"
	}
	_, werr := f.WriteString(lead + line + "\n")
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	return werr
}

func (g gateway) PluginEnabled(cwd, plugin string) bool {
	code, out, _, _ := run(cwd, g.claude, "plugin", "list", "--json")
	if code != 0 {
		return false
	}
	var rows []any
	if json.Unmarshal([]byte(out), &rows) != nil {
		return false
	}
	for _, row := range rows {
		if r, ok := row.(map[string]any); ok && r["id"] == plugin && r["enabled"] == true {
			return true
		}
	}
	return false
}

func (g gateway) InstallPlugin(cwd, plugin string) (int, message.Text) {
	code, out, errOut, failure := run(cwd, g.claude, "plugin", "install", plugin, "--scope", "local")
	return code, message.New("%s%s%s", "%s%s%s", out, errOut, failure)
}
