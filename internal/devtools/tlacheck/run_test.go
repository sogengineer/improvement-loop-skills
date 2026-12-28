//declscope:core

package tlacheck

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/devtools/tlacheck/dockertarget"
)

type fakeSpecs struct {
	listed []string
	files  map[string]string
}

func (s *fakeSpecs) SpecFiles() ([]string, error) {
	var specs []string
	for _, f := range s.listed {
		if strings.HasSuffix(f, ".tla") {
			specs = append(specs, f)
		}
	}
	return specs, nil
}

func (s *fakeSpecs) Files() ([]string, error) { return s.listed, nil }
func (s *fakeSpecs) ReadWorking(rel string) ([]byte, bool) {
	text, ok := s.files[rel]
	return []byte(text), ok
}

type fakeDocker struct {
	problem   string
	buildCode int
	buildText string
	outputs   map[string]string
	codes     map[string]int
	ran       []string
	staged    map[string][]string
}

func (d *fakeDocker) target() (dockertarget.Target, string) {
	return dockertarget.Target{Context: "ctx", Builder: "b"}, d.problem
}

func (d *fakeDocker) build(_ dockertarget.Target, tag string) (code int, output string) {
	d.ran = append(d.ran, "build "+tag)
	return d.buildCode, d.buildText
}

func (d *fakeDocker) runSpec(_ dockertarget.Target, _, name string, staged map[string][]byte) (code int, output string) {
	d.ran = append(d.ran, "run "+name)
	if d.staged == nil {
		d.staged = map[string][]string{}
	}
	for base := range staged {
		d.staged[name] = append(d.staged[name], base)
	}
	return d.codes[name], d.outputs[name]
}

func newChecker(s *fakeSpecs, d *fakeDocker, out *bytes.Buffer) checker {
	return checker{specs: s, docker: d, image: func() ([]byte, error) { return []byte("FROM x\n"), nil }, out: out}
}

const passedText = "5 states generated, 4 distinct states found, 0 states left on queue.\nModel checking completed. No error has been found.\n"

func world() (*fakeSpecs, *fakeDocker) {
	specs := &fakeSpecs{
		listed: []string{"spec/A.tla", "spec/A.cfg", "spec/B.tla", "spec/B.cfg", "spec/C.tla"},
		files: map[string]string{
			"spec/A.tla": "---- MODULE A ----\n", "spec/A.cfg": "INVARIANT Safe\nPROPERTY Live\n",
			"spec/B.tla": "---- MODULE B ----\nEXTENDS Naturals\n", "spec/B.cfg": "INVARIANT Ok\n", "spec/C.tla": "---- MODULE C ----\n",
		},
	}
	return specs, &fakeDocker{outputs: map[string]string{"A": passedText, "B": passedText}, codes: map[string]int{}}
}

func TestRunAllPassesWhenEverySpecPasses(t *testing.T) {
	specs, docker := world()
	specs.listed = specs.listed[:4]
	var out bytes.Buffer
	if code := newChecker(specs, docker, &out).runAll(nil); code != 0 {
		t.Fatalf("%d\n%s", code, out.String())
	}
	if !strings.Contains(out.String(), "A: 合格（調べた状態の数 4）確かめた性質: Safe、Live") || !strings.Contains(out.String(), "仕様 2 件: すべて合格") {
		t.Fatalf("%s", out.String())
	}
	if got := strings.Join(docker.ran, ","); !strings.HasPrefix(got, "build improvement-loop-tlc:") || !strings.HasSuffix(got, ",run A,run B") {
		t.Fatalf("イメージを組んでから仕様の順に回す: %s", got)
	}
}

func TestRunAllFailsOnAMissingConfigurationAndAViolation(t *testing.T) {
	specs, docker := world()
	docker.codes["A"] = 12
	docker.outputs["A"] = "Error: Invariant Safe is violated.\nState 1: <Initial predicate>\n/\\ x = 1\n\n3 states generated, 2 distinct states found, 0 states left on queue.\n"
	var out bytes.Buffer
	code := newChecker(specs, docker, &out).runAll(nil)
	for _, part := range []string{"A: 不合格（調べた状態の数 2）", "破られた性質: Safe", "| 1 | Initial predicate | 1 |", "C: 不合格（調べた状態の数 不明）確かめた性質: なし", "大きさの記述（.cfg）が仕様の横に無い", "仕様 3 件: 不合格あり"} {
		if code != 1 || !strings.Contains(out.String(), part) {
			t.Fatalf("%q が無い（%d）\n%s", part, code, out.String())
		}
	}
	if strings.Contains(strings.Join(docker.ran, ","), "run C") {
		t.Fatal(".cfg の無い仕様は TLC に渡さない")
	}
}

func TestRunAllStopsWithoutDockerOrWithAFingerprintMismatch(t *testing.T) {
	specs, docker := world()
	docker.problem = "docker が無い"
	var out bytes.Buffer
	if code := newChecker(specs, docker, &out).runAll(nil); code != exitNoDocker || !strings.Contains(out.String(), "Docker が使えない: docker が無い") {
		t.Fatalf("%d %s", code, out.String())
	}
	specs, docker = world()
	docker.buildCode, docker.buildText = 1, "digest mismatch: x"
	out.Reset()
	if code := newChecker(specs, docker, &out).runAll(nil); code != exitFingerprint || !strings.Contains(out.String(), "指紋が合わない: 検査器（tla2tools.jar）") {
		t.Fatalf("%d %s", code, out.String())
	}
	docker.buildText = "boom\nlast line"
	out.Reset()
	if code := newChecker(specs, docker, &out).runAll(nil); code != exitFailed || !strings.Contains(out.String(), "イメージを組めない: boom\nlast line") {
		t.Fatalf("%d %s", code, out.String())
	}
}

func TestRunAllRunsOnlyTheNamedSpecsAndRejectsUnknownOnes(t *testing.T) {
	specs, docker := world()
	var out bytes.Buffer
	if code := newChecker(specs, docker, &out).runAll([]string{"spec/B.tla"}); code != 0 || strings.Contains(strings.Join(docker.ran, ","), "run A") {
		t.Fatalf("%d %v", code, docker.ran)
	}
	out.Reset()
	if code := newChecker(specs, docker, &out).runAll([]string{"spec/Z.tla"}); code != 1 || !strings.Contains(out.String(), "指定の仕様が追跡している仕様に無い: spec/Z.tla") {
		t.Fatalf("%d %s", code, out.String())
	}
}

func TestRunAllHandsOnlyTheFilesAFileNeeds(t *testing.T) {
	specs, docker := world()
	specs.files["spec/A.tla"] = "---- MODULE A ----\nEXTENDS B, Naturals\n"
	var out bytes.Buffer
	newChecker(specs, docker, &out).runAll([]string{"spec/A.tla"})
	if got := strings.Join(docker.staged["A"], ","); len(docker.staged["A"]) != 3 || !strings.Contains(got, "B.tla") || strings.Contains(got, "C.tla") {
		t.Fatalf("仕様・.cfg・EXTENDS の先だけを渡す: %v", docker.staged["A"])
	}
}

func TestRunAllTreatsATimeoutWithoutAVerdictAsAFailure(t *testing.T) {
	specs, docker := world()
	docker.codes["A"] = -1
	docker.outputs["A"] = "context deadline exceeded"
	var out bytes.Buffer
	if code := newChecker(specs, docker, &out).runAll([]string{"spec/A.tla"}); code != 1 || !strings.Contains(out.String(), "TLC が終わらなかった: context deadline exceeded") {
		t.Fatalf("%d %s", code, out.String())
	}
}

func TestExitCodeIsZeroOnlyWhenEverySpecPassed(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		specs, docker := world()
		specs.listed = specs.listed[:4]
		want := 0
		for _, name := range []string{"A", "B"} {
			if rapid.Bool().Draw(r, name) {
				docker.codes[name], docker.outputs[name] = 2, "Error: Invariant X is violated.\n"
				want = 1
			}
		}
		var out bytes.Buffer
		if code := newChecker(specs, docker, &out).runAll(nil); code != want {
			r.Fatalf("終了コード %d（期待 %d）", code, want)
		}
	})
}

func TestMainReadsTheTrackedSpecsAndTheImageSourceOfTheRoot(t *testing.T) {
	root := t.TempDir()
	for rel, body := range map[string]string{"spec/A.tla": "a", "tools/tla/Dockerfile": "FROM x\n"} {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("git", "init", "-q")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	var out bytes.Buffer
	if code := Main([]string{"--root", root, "--spec", "spec/A.tla"}, &out, &out); code != exitFailed || !strings.Contains(out.String(), "指定の仕様が追跡している仕様に無い: spec/A.tla") {
		t.Fatalf("追跡していない仕様は回さない: %d %s", code, out.String())
	}
	if body, err := dockerfileOf(root)(); err != nil || string(body) != "FROM x\n" {
		t.Fatalf("%q %v", body, err)
	}
	if code := Main([]string{"--bogus"}, &out, &out); code != exitUsage {
		t.Fatalf("知らない引数: %d", code)
	}
}
