//declscope:core

package hookcase

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	Placeholder = "{tree}"
	CasesFile   = "testdata/hooks/cases.json"
	PluginDir   = "plugins/improvement-loop-guards"
)

var Hooks = []string{"pr-permission", "property-guard", "ui-principles", "comment-policy"}

type Case struct {
	Name     string            `json:"name"`
	Hook     string            `json:"hook"`
	Group    string            `json:"group"`
	Stdin    json.RawMessage   `json:"stdin"`
	StdinRaw *string           `json:"stdin_raw"`
	Env      map[string]string `json:"env"`
	Files    map[string]string `json:"files"`
	Symlinks map[string]string `json:"symlinks"`
	FromBase map[string]string `json:"from_base"`
	Git      bool              `json:"git"`
	Bench    bool              `json:"bench"`
}

type file struct {
	Version int    `json:"version"`
	Cases   []Case `json:"cases"`
}

func Load(repo string) ([]Case, error) {
	data, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(CasesFile)))
	if err != nil {
		return nil, fmt.Errorf("見本を読めない: %w", err)
	}
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("見本が JSON として読めない: %w", err)
	}
	return f.Cases, nil
}

type Base struct {
	Dir    string
	Commit string
	// WHY: 固めた Python を .py で置くと行数を数える道具に拾われるので、.txt を付けて持つ
	Suffix string
}

func (b Base) PluginRoot() string {
	return filepath.Join(b.Dir, filepath.FromSlash(PluginDir))
}

func (b Base) Script(hook string) string {
	return filepath.Join(b.PluginRoot(), "hooks", hook+".py")
}

func git(repo string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
	var errOut bytes.Buffer
	cmd.Stderr = &errOut
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(errOut.String()))
	}
	return out, nil
}

var ErrNoPython = errors.New("base に Python のフックが無い")

func BaseRef(repo string) (string, error) {
	if ref := os.Getenv("HOOK_CHARACTERIZE_BASE"); ref != "" {
		return ref, nil
	}
	for _, ref := range []string{"main", "origin/main"} {
		if _, err := git(repo, "rev-parse", "--verify", "--quiet", ref+"^{commit}"); err == nil {
			return ref, nil
		}
	}
	return "", errors.New("base（main・origin/main）が無い。HOOK_CHARACTERIZE_BASE で base を指す")
}

func Extract(repo, ref, dir string, extra ...string) (Base, error) {
	out, err := git(repo, "merge-base", "HEAD", ref)
	if err != nil {
		return Base{}, err
	}
	commit := strings.TrimSpace(string(out))
	for _, path := range append([]string{PluginDir}, extra...) {
		// WHY: 無いパスを git archive に渡すと pathspec で先に落ち、Python を消した後の base を ErrNoPython と見分けられない
		listed, err := git(repo, "ls-tree", "--name-only", commit, "--", path)
		if err != nil {
			return Base{}, err
		}
		if len(bytes.TrimSpace(listed)) == 0 {
			return Base{}, fmt.Errorf("%w: base %s に %s が無い", ErrNoPython, commit, path)
		}
	}
	archive, err := git(repo, append([]string{"archive", "--format=tar", commit, PluginDir}, extra...)...)
	if err != nil {
		return Base{}, err
	}
	r := tar.NewReader(bytes.NewReader(archive))
	count := 0
	for {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Base{}, fmt.Errorf("base の取り出しを読めない: %w", err)
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		target := filepath.Join(dir, filepath.FromSlash(h.Name))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return Base{}, fmt.Errorf("base の置き場を作れない: %w", err)
		}
		body, err := io.ReadAll(r)
		if err != nil {
			return Base{}, fmt.Errorf("base のファイルを読めない: %w", err)
		}
		if err := os.WriteFile(target, body, 0o644); err != nil {
			return Base{}, fmt.Errorf("base のファイルを書けない: %w", err)
		}
		count++
	}
	base := Base{Dir: dir, Commit: commit}
	for _, hook := range Hooks {
		if _, err := os.Stat(base.Script(hook)); err != nil {
			return Base{}, fmt.Errorf("%w: base %s に %s が無い: %w", ErrNoPython, commit, hook, err)
		}
	}
	if count == 0 {
		return Base{}, fmt.Errorf("base %s から何も取り出せない", commit)
	}
	return base, nil
}

func (c Case) Setup(tree string, base Base) error {
	if err := os.RemoveAll(tree); err != nil {
		return fmt.Errorf("置き場を消せない: %w", err)
	}
	if err := os.MkdirAll(tree, 0o755); err != nil {
		return fmt.Errorf("置き場を作れない: %w", err)
	}
	if c.Git {
		if err := os.Mkdir(filepath.Join(tree, ".git"), 0o755); err != nil {
			return fmt.Errorf(".git を作れない: %w", err)
		}
	}
	write := func(rel string, body []byte) error {
		target := filepath.Join(tree, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return fmt.Errorf("%s のフォルダを作れない: %w", rel, err)
		}
		if err := os.WriteFile(target, body, 0o644); err != nil {
			return fmt.Errorf("%s を書けない: %w", rel, err)
		}
		return nil
	}
	for rel, body := range c.Files {
		if err := write(rel, []byte(strings.ReplaceAll(body, Placeholder, tree))); err != nil {
			return err
		}
	}
	for rel, from := range c.FromBase {
		body, err := os.ReadFile(filepath.Join(base.Dir, filepath.FromSlash(from)+base.Suffix))
		if err != nil {
			return fmt.Errorf("base の %s を読めない: %w", from, err)
		}
		if err := write(rel, body); err != nil {
			return err
		}
	}
	for rel, target := range c.Symlinks {
		link := filepath.Join(tree, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
			return fmt.Errorf("%s のフォルダを作れない: %w", rel, err)
		}
		if err := os.Symlink(strings.ReplaceAll(target, Placeholder, tree), link); err != nil {
			return fmt.Errorf("%s のリンクを作れない: %w", rel, err)
		}
	}
	return nil
}

func (c Case) Input(tree string) []byte {
	if c.StdinRaw != nil {
		return []byte(*c.StdinRaw)
	}
	return bytes.ReplaceAll(c.Stdin, []byte(Placeholder), []byte(tree))
}

func (c Case) Environ(tree string, base Base) []string {
	env := []string{"CLAUDE_PLUGIN_ROOT=" + base.PluginRoot(), "PYTHONDONTWRITEBYTECODE=1"}
	for _, key := range []string{"PATH", "HOME", "LANG", "LC_ALL", "LC_CTYPE", "TMPDIR"} {
		if v, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+v)
		}
	}
	for k, v := range c.Env {
		env = append(env, k+"="+strings.ReplaceAll(v, Placeholder, tree))
	}
	return env
}

type Result struct {
	Code           int
	Stdout, Stderr string
}

func Run(argv []string, stdin []byte, env []string, dir string) (Result, error) {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdin = bytes.NewReader(stdin)
	cmd.Env = env
	cmd.Dir = dir
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return Result{Stdout: out.String(), Stderr: errOut.String()}, nil
	case errors.As(err, &exit):
		return Result{Code: exit.ExitCode(), Stdout: out.String(), Stderr: errOut.String()}, nil
	}
	return Result{}, fmt.Errorf("%s を起こせない: %w", argv[0], err)
}

func PythonArgv(base Base, hook string) []string {
	return []string{"python3", base.Script(hook)}
}

func GoArgv(loopctl, hook string) []string {
	return []string{loopctl, "hook", hook}
}

func BuildLoopctl(repo, dir string) (string, error) {
	bin := filepath.Join(dir, "loopctl")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/loopctl")
	cmd.Dir = repo
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("loopctl を組めない: %w: %s", err, out)
	}
	return bin, nil
}
