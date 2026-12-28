//go:build unix

//declscope:namespace main

package scenario

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

//declscope:shared
const mainRoleEnv = "LOOP_SCENARIO_ROLE"

//declscope:shared
const (
	mainRoleRunner = "runner"
	mainRoleStep   = "step"
)

//declscope:shared
var mainFakes = map[string]string{}

func TestMain(m *testing.M) {
	switch os.Getenv(mainRoleEnv) {
	case mainRoleRunner:
		os.Exit(standinRunnerMain())
	case mainRoleStep:
		os.Exit(standinStepMain())
	}
	os.Exit(mainRun(m))
}

func mainRun(m *testing.M) int {
	dir, err := os.MkdirTemp("", "loop-scenario-fakes-")
	if err != nil {
		standinWarn(err)
		return 1
	}
	defer func() {
		_ = os.RemoveAll(dir) // WHY: 一時のフォルダ。消せなくても筋書きの結果は変わらない
	}()
	for _, pkg := range []string{"fakeagent", "fakegithub"} {
		out := filepath.Join(dir, pkg)
		cmd := exec.Command("go", "build", "-o", out, "./"+pkg)
		if raw, err := cmd.CombinedOutput(); err != nil {
			standinWarn(fmt.Sprintf("%s を組み立てられない: %v\n%s", pkg, err, raw))
			return 1
		}
		mainFakes[pkg] = out
	}
	return m.Run()
}
