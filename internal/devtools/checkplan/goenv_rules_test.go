//declscope:core

package checkplan

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"pgregory.net/rapid"
)

var goResultSettings = []string{"GOFLAGS", "GOEXPERIMENT", "CGO_ENABLED", "GOOS", "GOARCH", "GOAMD64", "GOARM", "GODEBUG",
	"GOWORK", "GOTOOLCHAIN", "GOENV", "GOMAXPROCS", "CGO_CFLAGS"}

// WHY: GOFLAGS='-run=^$' のように結果を変える値を指紋から外すと、一度も走らなかった成功を使い回す
func TestTreeUnitRunsAgainWhenAGoSettingThatChangesTheResultChanges(t *testing.T) {
	c := check{ID: "U1", Commands: cmds("go", "test", "./...")}
	rapid.Check(t, func(r *rapid.T) {
		tl, _, _ := testTool(t, newFakeWorktree())
		name := rapid.SampledFrom(goResultSettings).Draw(r, "name")
		t.Setenv(name, "-run=^$")
		tr := trees{work: "w", index: "i", head: "h"}
		decide := func() decision { return tl.decide(tl.treeUnit(c, tr, "", "mb", ""), false, c.Commands) }
		first := decide()
		if err := tl.record(first, "h", "t"); err != nil {
			r.Fatal(err)
		}
		t.Setenv(name, "-run=^$"+smallText().Draw(r, "suffix"))
		if again := decide(); again.skip {
			r.Fatalf("%s を変えても前の結果を使った（%s）", name, again.reason)
		}
	})
}

// WHY: go env -w で書いた GOFLAGS は環境変数に出ないので、Go が実際に使う値を道具の版と一緒に指紋に入れる
func TestHostToolchainChangesWhenTheGoEnvFileChangesTheFlags(t *testing.T) {
	file := filepath.Join(t.TempDir(), "env")
	t.Setenv("GOENV", file)
	t.Setenv("GOFLAGS", "")
	read := func(body string) []any {
		if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return hostToolchain()()
	}
	if before, after := read(""), read("GOFLAGS=-run=^$\n"); reflect.DeepEqual(before, after) {
		t.Fatalf("go env の GOFLAGS を変えても道具の版が同じ: %v", after)
	}
}
