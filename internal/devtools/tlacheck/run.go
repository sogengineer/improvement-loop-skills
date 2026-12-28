//declscope:core

package tlacheck

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/devtools/checkplan"
	"github.com/sogengineer/improvement-loop-skills/internal/devtools/tlacheck/dockertarget"
)

const (
	exitPassed      = 0
	exitFailed      = 1
	exitNoDocker    = 2
	exitFingerprint = 3
	exitUsage       = 2
	imageName       = "improvement-loop-tlc"
	tagWidth        = 12
	tailLines       = 6
	buildTailLines  = 8
	runTimeout      = 3000 * time.Second
)

type specs interface {
	SpecFiles() ([]string, error)
	Files() ([]string, error)
	ReadWorking(rel string) ([]byte, bool)
}

type docker interface {
	target() (dockertarget.Target, string)
	build(t dockertarget.Target, tag string) (code int, output string)
	runSpec(t dockertarget.Target, tag, name string, staged map[string][]byte) (code int, output string)
}

type checker struct {
	specs  specs
	docker docker
	image  func() ([]byte, error)
	out    io.Writer
}

type onlySpecs []string

func (o *onlySpecs) String() string { return "" }

func (o *onlySpecs) Set(value string) error {
	*o = append(*o, value)
	return nil
}

func Main(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("tlacheck", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", ".", "リポジトリの根")
	var only onlySpecs
	flags.Var(&only, "spec", "この仕様（.tla の相対パス）だけ回す。重ねて指定できる")
	if flags.Parse(args) != nil {
		return exitUsage
	}
	abs, err := filepath.Abs(*root)
	if err != nil {
		return exitUsage
	}
	return checker{specs: checkplan.NewGit(abs), docker: dockerRun{root: abs}, image: dockerfileOf(abs), out: stdout}.runAll(only)
}

func dockerfileOf(root string) func() ([]byte, error) {
	return func() ([]byte, error) { return os.ReadFile(filepath.Join(root, "tools", "tla", "Dockerfile")) }
}

func (c checker) say(text string) {
	_, _ = fmt.Fprintln(c.out, text) // WHY: 出力先に書けないときは知らせる先が無く、終了コードで伝える
}

func tailOf(text string, n int) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}

func (c checker) runAll(only []string) int {
	listed, _ := c.specs.SpecFiles() // WHY: 一覧を取れなければ仕様が無いものとして扱う（指定があれば「無い」と出る）
	chosen := listed
	if len(only) > 0 {
		var missing []string
		for _, name := range only {
			if !slices.Contains(listed, name) {
				missing = append(missing, name)
			}
		}
		if len(missing) > 0 {
			c.say(fmt.Sprintf("指定の仕様が追跡している仕様に無い: %s", strings.Join(missing, "、")))
			return exitFailed
		}
		chosen = slices.DeleteFunc(slices.Clone(listed), func(s string) bool { return !slices.Contains(only, s) })
	}
	target, problem := c.docker.target()
	if problem != "" {
		c.say("Docker が使えない: " + problem)
		return exitNoDocker
	}
	source, err := c.image()
	if err != nil {
		c.say(err.Error())
		return exitFailed
	}
	sum := sha256.Sum256(source)
	tag := fmt.Sprintf("%s:%s", imageName, hex.EncodeToString(sum[:])[:tagWidth])
	if code, text := c.docker.build(target, tag); code != 0 {
		if names := fingerprintFailures(text); len(names) > 0 {
			c.say("指紋が合わない: " + strings.Join(names, "、"))
			return exitFingerprint
		}
		c.say("イメージを組めない: " + tailOf(text, buildTailLines))
		return exitFailed
	}
	failed := false
	for _, spec := range chosen {
		v := c.runSpec(spec, target, tag)
		c.say(v.report())
		failed = failed || !v.passed
	}
	if failed {
		c.say(fmt.Sprintf("\n仕様 %d 件: 不合格あり", len(chosen)))
		return exitFailed
	}
	c.say(fmt.Sprintf("\n仕様 %d 件: すべて合格", len(chosen)))
	return exitPassed
}

func (c checker) runSpec(spec string, target dockertarget.Target, tag string) verdict {
	name := strings.TrimSuffix(path.Base(spec), ".tla")
	listed, _ := c.specs.Files() // WHY: 一覧を取れなければ参照を導けない所が「見つけられない」として下で出る
	files, unknown := checkplan.SpecInputs(c.specs.ReadWorking, spec, listed)
	staged := map[string][]byte{}
	for _, rel := range files {
		if body, ok := c.specs.ReadWorking(rel); ok {
			staged[path.Base(rel)] = body
		}
	}
	cfg, hasCfg := staged[name+".cfg"]
	v := verdict{name: name, properties: configProperties(string(cfg))}
	if !hasCfg {
		v.note = "大きさの記述（.cfg）が仕様の横に無い"
		return v
	}
	code, text := c.docker.runSpec(target, tag, name, staged)
	v.states = parseStates(text)
	if code == 0 && v.states != "" && strings.Contains(text, "No error has been found") {
		v.passed = true
		return v
	}
	if v.broken = brokenProperty(text); v.broken == "" {
		v.note = "TLC が終わらなかった: " + tailOf(text, tailLines)
		for _, u := range unknown {
			v.note += "\n  読むファイルを拾えなかった所: " + u
		}
		return v
	}
	v.trace, _ = parseTrace(text) // WHY: 反例を読めなければ表を出さず、下で TLC の出力の末尾を出す
	v.actions = parseActions(text)
	if len(v.trace) == 0 {
		v.note = "反例を読めなかった。TLC の出力の末尾: " + tailOf(text, tailLines)
	}
	return v
}

// WHY: ワーカーを増やすと、見つかる反例が回すたびに変わる
type dockerRun struct {
	root string
}

func (d dockerRun) target() (dockertarget.Target, string) {
	return dockertarget.Resolve(dockertarget.Exec)
}

func (d dockerRun) build(t dockertarget.Target, tag string) (code int, output string) {
	return dockertarget.Within(runTimeout, []string{"docker", "--context", t.Context, "build", "--builder", t.Builder, "-t", tag, filepath.Join(d.root, "tools", "tla")})
}

func (d dockerRun) runSpec(t dockertarget.Target, tag, name string, staged map[string][]byte) (code int, output string) {
	out, err := os.MkdirTemp("", "tla-check-")
	if err != nil {
		return -1, err.Error()
	}
	defer func() { _ = os.RemoveAll(out) }() // WHY: 出力先の一時フォルダを消せなくても検査の結果は変えない
	staging, err := os.MkdirTemp("", "tla-spec-")
	if err != nil {
		return -1, err.Error()
	}
	defer func() { _ = os.RemoveAll(staging) }() // WHY: 仕様を写した一時フォルダを消せなくても検査の結果は変えない
	for base, body := range staged {
		if err := os.WriteFile(filepath.Join(staging, base), body, 0o644); err != nil {
			return -1, err.Error()
		}
	}
	return dockertarget.Within(runTimeout, []string{
		"docker", "--context", t.Context, "run", "--rm", "--network", "none", "--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()),
		"-v", staging + ":/spec:ro", "-v", out + ":/out", tag, "java", "-XX:+UseParallelGC", "-cp", "/opt/tla2tools.jar",
		"tlc2.TLC", "-workers", "1", "-fp", "0", "-nowarning", "-metadir", "/out/states",
		"-config", fmt.Sprintf("/spec/%s.cfg", name), fmt.Sprintf("/spec/%s.tla", name),
	})
}
