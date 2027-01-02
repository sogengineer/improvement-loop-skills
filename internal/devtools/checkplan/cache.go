//declscope:core

package checkplan

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	cacheScheme      = 1
	treeUnitName     = "tree"
	keepNote         = "控えの置き場（.git の中）を決められない"
	shownChanges     = 3
	keepDays         = 14
	hoursPerDay      = 24
	unitKeyWidth     = 24
	keepRuns         = 5000
	checkPlanPackage = "./internal/devtools/checkplan/..."
)

type tool struct {
	root       string
	wt         worktree
	dir        string
	now        func() time.Time
	start      time.Time
	toolchain  func() []any
	sources    func(packages ...string) ([]string, error)
	runCommand func(c command, buildsImage bool) int
	out, errs  io.Writer
	seen       transcript
	broke      []string
}

type inputs struct {
	files   map[string]bool
	unknown []string
}

type unit struct {
	check, name, label string
	in                 inputs
	extra              map[string]any
}

type decision struct {
	unit     unit
	digest   string
	manifest map[string]any
	skip     bool
	reason   string
	hit      []string
}

func newInputs() inputs {
	return inputs{files: map[string]bool{}}
}

func (i inputs) merge(other inputs) inputs {
	out := newInputs()
	seen := map[string]bool{}
	for _, in := range []inputs{i, other} {
		for f := range in.files {
			out.files[f] = true
		}
		for _, u := range in.unknown {
			seen[u] = true
		}
	}
	if len(seen) > 0 {
		out.unknown = sortedKeys(seen)
	}
	return out
}

func canonicalJSON(value any) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if enc.Encode(value) != nil {
		return nil
	}
	return bytes.TrimRight(buf.Bytes(), "\n")
}

func hashOf(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

func unitKey(check, name string) string {
	return hashOf([]byte(check + "\x00" + name))[:unitKeyWidth]
}

func (t *tool) mono() float64 { return t.now().Sub(t.start).Seconds() }

func (t *tool) passedPath(digest string) string {
	return filepath.Join(t.dir, "passed", digest+".json")
}

func (t *tool) latestPath(key string) string {
	return filepath.Join(t.dir, "latest", key+".json")
}

func writeReplacing(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.%d.tmp", path, os.Getpid())
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (t *tool) prune() {
	limit := t.now().Add(-keepDays * hoursPerDay * time.Hour)
	for _, sub := range []string{"passed", "latest"} {
		entries, _ := os.ReadDir(filepath.Join(t.dir, sub)) // WHY: 置き場がまだ無ければ消す物も無い
		for _, e := range entries {
			if info, err := e.Info(); err == nil && info.ModTime().Before(limit) {
				_ = os.Remove(filepath.Join(t.dir, sub, e.Name())) // WHY: 古い控えを消せなくても次の検査で消す。検査は止めない
			}
		}
	}
}

func (t *tool) fingerprint(u unit, commands []command) (digest string, manifest map[string]any, problem string) {
	hashes := map[string]any{}
	for _, rel := range sortedKeys(u.in.files) {
		body, ok := t.wt.ReadWorking(rel)
		if !ok {
			return "", nil, fmt.Sprintf("入力 %s を読めない", rel)
		}
		hashes[rel] = hashOf(body)
	}
	sources, err := t.sources(checkPlanPackage)
	tools := map[string]any{}
	for _, rel := range sources {
		body, ok := t.wt.ReadWorking(rel)
		if !ok {
			err = fmt.Errorf("%s を読めない", rel)
			break
		}
		tools[rel] = hashOf(body)
	}
	if err != nil {
		return "", nil, fmt.Sprintf("省く決まりの口を読めない（%s）", err)
	}
	cmds := make([]any, 0, len(commands))
	for _, c := range commands {
		argv := make([]any, 0, len(c.Argv))
		for _, a := range c.Argv {
			argv = append(argv, a)
		}
		cmds = append(cmds, map[string]any{"cwd": c.Cwd, "argv": argv})
	}
	extra := u.extra
	if extra == nil {
		extra = map[string]any{}
	}
	manifest = map[string]any{
		"scheme": cacheScheme, "check": u.check, "unit": u.name, "toolchain": t.toolchain(),
		"tools": tools, "files": hashes, "extra": extra, "commands": cmds,
	}
	return hashOf(canonicalJSON(manifest)), manifest, ""
}

func readObject(path string) (obj map[string]any, problem string) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ""
	}
	if err != nil {
		return nil, "控えを読めない"
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if dec.Decode(&obj) != nil || obj == nil {
		return nil, "控えの形が違う"
	}
	return obj, ""
}

func (t *tool) lookup(digest, check, name string) (found map[string]any, problem string) {
	stored, problem := readObject(t.passedPath(digest))
	if stored == nil {
		return nil, problem
	}
	manifest, ok := stored["manifest"].(map[string]any)
	if !ok || hashOf(canonicalJSON(manifest)) != digest || stored["digest"] != digest ||
		stored["check"] != check || stored["unit"] != name || manifest["check"] != check || manifest["unit"] != name {
		return nil, "控えの中身が指紋と合わない"
	}
	_, headOK := stored["head"].(string)
	_, timeOK := stored["time"].(string)
	if !headOK || !timeOK {
		return nil, "控えに通った版と時刻が無い"
	}
	return stored, ""
}

func (t *tool) record(d decision, head, when string) error {
	if d.digest == "" {
		return nil
	}
	record := map[string]any{"check": d.unit.check, "unit": d.unit.name, "digest": d.digest, "head": head, "time": when, "manifest": d.manifest}
	if err := writeReplacing(t.passedPath(d.digest), canonicalJSON(record)); err != nil {
		return err
	}
	if err := writeReplacing(t.latestPath(unitKey(d.unit.check, d.unit.name)), canonicalJSON(map[string]any{"digest": d.digest})); err != nil {
		return err
	}
	t.prune()
	return nil
}

func (t *tool) changed(u unit, manifest map[string]any) string {
	latest, _ := readObject(t.latestPath(unitKey(u.check, u.name)))
	digest, _ := latest["digest"].(string)
	old, _ := t.lookup(digest, u.check, u.name)
	if digest == "" || old == nil {
		return ""
	}
	before, _ := old["manifest"].(map[string]any)
	var names []string
	for _, k := range []string{"toolchain", "tools", "extra", "commands"} {
		if string(canonicalJSON(before[k])) != string(canonicalJSON(manifest[k])) {
			names = append(names, k)
		}
	}
	fb, _ := before["files"].(map[string]any)
	fa, _ := manifest["files"].(map[string]any)
	moved := map[string]bool{}
	for _, files := range []map[string]any{fb, fa} {
		for k := range files {
			if fb[k] != fa[k] {
				moved[k] = true
			}
		}
	}
	names = append(names, sortedKeys(moved)...)
	if len(names) == 0 {
		return "指紋の中身"
	}
	shown := strings.Join(names[:min(len(names), shownChanges)], "、")
	if len(names) > shownChanges {
		shown += fmt.Sprintf(" ほか %d", len(names)-shownChanges)
	}
	return shown
}

func (t *tool) decide(u unit, noSkip bool, commands []command) decision {
	digest, manifest, problem := t.fingerprint(u, commands)
	flow := decision{unit: u, manifest: manifest}
	switch {
	case len(u.in.unknown) > 0:
		more := ""
		if len(u.in.unknown) > 1 {
			more = fmt.Sprintf(" ほか %d", len(u.in.unknown)-1)
		}
		flow.reason = fmt.Sprintf("入力に分からない所があるので流す（%s%s）", u.in.unknown[0], more)
		return flow
	case digest == "":
		flow.reason = fmt.Sprintf("指紋を取れないので流す（%s）", problem)
		return flow
	}
	flow.digest = digest
	if noSkip {
		flow.reason = "--no-skip が指定された"
		return flow
	}
	if t.dir == "" {
		flow.reason = keepNote + "ので流す"
		return flow
	}
	hit, broken := t.lookup(digest, u.check, u.name)
	changed := ""
	if hit == nil && broken == "" {
		changed = t.changed(u, manifest)
	}
	switch {
	case hit != nil:
		now := t.now()
		for _, path := range []string{t.passedPath(digest), t.latestPath(unitKey(u.check, u.name))} {
			_ = os.Chtimes(path, now, now) // WHY: 消す時の目安の時刻を更新するだけで、書けなくても検査は止めない
		}
		head, _ := hit["head"].(string)
		when, _ := hit["time"].(string)
		flow.skip, flow.hit = true, []string{head, when}
		flow.reason = fmt.Sprintf("前に通った版と入力が同じなので省いた（%s・%s）", head, when)
	case broken != "":
		flow.reason = fmt.Sprintf("控えが壊れているので流す（%s）", broken)
	case changed != "":
		flow.reason = fmt.Sprintf("入力が変わった（%s）", changed)
	default:
		flow.reason = "前に通った控えが無い"
	}
	return flow
}

func (t *tool) appendRun(line []byte) error {
	path := filepath.Join(t.dir, "runs.jsonl")
	if err := os.MkdirAll(t.dir, 0o755); err != nil {
		return err
	}
	return withLock(filepath.Join(t.dir, "runs.lock"), func() error {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		_, err = f.Write(append(append([]byte(nil), line...), '\n'))
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		data, readErr := os.ReadFile(path)
		if err != nil || readErr != nil {
			return errors.Join(err, readErr)
		}
		lines := bytes.SplitAfter(data, []byte("\n"))
		if len(lines[len(lines)-1]) == 0 {
			lines = lines[:len(lines)-1]
		}
		if len(lines) <= keepRuns {
			return nil
		}
		entries, _ := os.ReadDir(t.dir) // WHY: 書けた直後の置き場なので読めないことは無く、読めなければ消す物も無い
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "runs.jsonl.") && strings.HasSuffix(e.Name(), ".tmp") {
				if err := os.Remove(filepath.Join(t.dir, e.Name())); err != nil {
					return err
				}
			}
		}
		return writeReplacing(path, bytes.Join(lines[len(lines)-keepRuns:], nil))
	})
}

func readLines(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	lines := strings.SplitAfter(string(data), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if line != "" {
			out = append(out, strings.TrimSuffix(line, "\n"))
		}
	}
	return out, nil
}
