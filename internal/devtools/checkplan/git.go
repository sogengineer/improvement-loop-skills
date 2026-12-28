//declscope:core

// WHY: git の失敗を空の結果にすると回すべき検査が抜けるので、失敗は呼ぶ側へ返す
package checkplan

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

var errDiff = errors.New("git で差分を取れなかった")

type trees struct {
	work, index, head string
}

type worktree interface {
	mergeBase(base string) (string, bool)
	changedFiles(mergeBase string) ([]string, error)
	deletedFiles(mergeBase string) ([]string, error)
	tracked() ([]string, error)
	Files() ([]string, error)
	SpecFiles() ([]string, error)
	ReadWorking(rel string) ([]byte, bool)
	readAt(rev, rel string) ([]byte, bool)
	trees() (trees, string)
	headID() (string, bool)
	headLabel() string
}

type Git struct {
	root string
}

func NewGit(root string) Git {
	return Git{root: root}
}

func (g Git) git(env []string, args ...string) (code int, out string) {
	cmd := exec.Command("git", append([]string{"-c", "core.quotePath=false"}, args...)...)
	cmd.Dir, cmd.Env = g.root, env
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode(), stdout.String()
		}
		return -1, err.Error()
	}
	return 0, stdout.String()
}

func (g Git) line(args ...string) (string, bool) {
	code, out := g.git(nil, args...)
	out = strings.TrimSpace(out)
	return out, code == 0 && out != ""
}

func (g Git) names(args ...string) ([]string, error) {
	code, out := g.git(nil, args...)
	if code != 0 {
		return nil, errDiff
	}
	var names []string
	for _, name := range strings.Split(out, "\x00") {
		if name != "" {
			names = append(names, name)
		}
	}
	return names, nil
}

func (g Git) mergeBase(base string) (string, bool) {
	return g.line("merge-base", "HEAD", base)
}

func (g Git) changedFiles(mergeBase string) ([]string, error) {
	tracked, err := g.names("diff", "--name-only", "-z", "--no-renames", mergeBase)
	untracked, errNew := g.names("ls-files", "--others", "--exclude-standard", "-z")
	if err != nil || errNew != nil {
		return nil, errDiff
	}
	seen := map[string]bool{}
	for _, name := range append(tracked, untracked...) {
		seen[name] = true
	}
	return sortedKeys(seen), nil
}

// WHY: 消したファイルは表に足せる行が無いので名指さない。選び方がすべて回す組を当てるので漏れない
func (g Git) deletedFiles(mergeBase string) ([]string, error) {
	return g.names("diff", "--name-only", "-z", "--no-renames", "--diff-filter=D", mergeBase)
}

func (g Git) tracked() ([]string, error) {
	return g.names("ls-files", "-z", "--cached", "--others", "--exclude-standard")
}

func (g Git) Files() ([]string, error) {
	names, err := g.tracked()
	found := map[string]bool{}
	for _, name := range names {
		if info, statErr := os.Stat(filepath.Join(g.root, name)); statErr == nil && info.Mode().IsRegular() {
			found[name] = true
		}
	}
	return sortedKeys(found), err
}

func (g Git) SpecFiles() ([]string, error) {
	names, err := g.names("ls-files", "-z", "*.tla")
	var specs []string
	for _, name := range names {
		if strings.HasSuffix(name, ".tla") {
			specs = append(specs, name)
		}
	}
	sort.Strings(specs)
	return specs, err
}

func (g Git) ReadWorking(rel string) ([]byte, bool) {
	full := filepath.Join(g.root, rel)
	if info, err := os.Stat(full); err != nil || !info.Mode().IsRegular() {
		return nil, false
	}
	data, err := os.ReadFile(full)
	return data, err == nil
}

func (g Git) readAt(rev, rel string) ([]byte, bool) {
	code, out := g.git(nil, "show", rev+":"+rel)
	return []byte(out), code == 0
}

func (g Git) headID() (string, bool) {
	return g.line("rev-parse", "HEAD")
}

func (g Git) headLabel() string {
	head, ok := g.line("rev-parse", "--short", "HEAD")
	if !ok {
		head = "HEAD 不明"
	}
	if code, status := g.git(nil, "status", "--porcelain"); code != 0 || strings.TrimSpace(status) != "" {
		head += "＋未コミットの変更"
	}
	return head
}

func (g Git) trees() (trees, string) {
	head, ok := g.line("rev-parse", "--verify", "--quiet", "HEAD^{tree}")
	if !ok {
		return trees{}, "HEAD の木のハッシュを取れない"
	}
	index, ok := g.line("write-tree")
	if !ok {
		return trees{}, "index の木のハッシュを取れない（解き途中の衝突など）"
	}
	const failed = "作業ツリーの木のハッシュを取れない"
	tmp, err := os.MkdirTemp("", "check-plan-tree-")
	if err != nil {
		return trees{}, failed
	}
	defer func() { _ = os.RemoveAll(tmp) }() // WHY: 木のハッシュを取るための一時の index を消せなくても結果は変えない
	env := append(os.Environ(), "GIT_INDEX_FILE="+filepath.Join(tmp, "index"))
	for _, args := range [][]string{{"read-tree", "HEAD"}, {"add", "-A", "--", "."}} {
		if code, _ := g.git(env, args...); code != 0 {
			return trees{}, failed
		}
	}
	code, work := g.git(env, "write-tree")
	if code != 0 || strings.TrimSpace(work) == "" {
		return trees{}, failed
	}
	return trees{work: strings.TrimSpace(work), index: index, head: head}, ""
}

func storeDir(root string) string {
	out, ok := Git{root: root}.line("rev-parse", "--git-common-dir")
	if !ok {
		return ""
	}
	if !filepath.IsAbs(out) {
		out = filepath.Join(root, out)
	}
	return filepath.Join(out, "check-plan-cache")
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
