//declscope:core

package hooks

import (
	"fmt"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/hooktest/hookcase"
)

// WHY: 作り直した期待を読まずに入れると、判定が弱まっても通る
func TestEveryCaseMatchesTheFrozenExpectation(t *testing.T) {
	readSources(t)
	cases, err := hookcase.Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	expected, err := loadFrozen(repo)
	if err != nil {
		t.Fatal(err)
	}
	if len(expected) != len(cases) {
		t.Fatalf("固めた期待が %d 件、見本が %d 件。見本を足したら HOOK_FREEZE_WRITE=1 で期待を作り直す", len(expected), len(cases))
	}
	work := realTemp(t)
	loopctl, err := hookcase.BuildLoopctl(repo, work)
	if err != nil {
		t.Fatal(err)
	}
	base := frozenBase(repo)
	absBase, err := filepath.Abs(base.Dir)
	if err != nil {
		t.Fatal(err)
	}
	base.Dir = absBase
	moved, err := loadDisposition(repo)
	if err != nil {
		t.Fatal(err)
	}
	var listed atomic.Int32
	t.Cleanup(func() {
		if got := int(listed.Load()); got != len(moved) {
			t.Errorf("移した・引退の表に %d 件あるが、固めた期待と違ったのは %d 件。表の名前の誤りか、もう同じになった見本が残っている", len(moved), got)
		}
	})
	for i, c := range cases {
		i, c := i, c
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			if expected[i].Name != c.Name {
				t.Fatalf("%d 件目の名前が違う。期待 %q、見本 %q。HOOK_FREEZE_WRITE=1 で作り直す", i, expected[i].Name, c.Name)
			}
			tree := filepath.Join(work, "trees", fmt.Sprint(i))
			res, files, before := runCase(t, c, tree, base, hookcase.GoArgv(loopctl, c.Hook))
			got := freeze(c.Name, res, before, files, tree, base)
			want := expected[i]
			if kind := moved[c.Name]; kind != "" {
				if got.Stdout == want.Stdout {
					t.Errorf("表にあるが固めた期待と同じ判定の文になった。表から外す")
				} else if why := dispositionProblem(kind, want, got); why != "" {
					t.Errorf("%s", why)
				}
				listed.Add(1)
				return
			}
			if got.Code != want.Code || got.Stdout != want.Stdout || got.Stderr != want.Stderr {
				t.Errorf("判定が固めた期待と違う\n期待: %+v\nGo:   %+v", want, got)
			}
			if !reflect.DeepEqual(got.Files, want.Files) || !reflect.DeepEqual(got.Removed, want.Removed) {
				t.Errorf("置き場に残したファイルが固めた期待と違う\n期待: %v 消した: %v\nGo:   %v 消した: %v", want.Files, want.Removed, got.Files, got.Removed)
			}
		})
	}
}
