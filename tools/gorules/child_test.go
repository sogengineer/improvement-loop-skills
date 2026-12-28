package main

import (
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

const childTestMode = "GORULES_TEST_CHILD_MODE"

func TestMain(m *testing.M) {
	if os.Getenv(childEnv) == "1" {
		switch os.Getenv(childTestMode) {
		case "exit-nonzero":
			os.Exit(3)
		case "exit-nonzero-except-darwin":
			if os.Getenv("GOOS") != "darwin" {
				os.Exit(3)
			}
		case "exit-nonzero-only-darwin-arm64":
			if os.Getenv("GOOS") == "darwin" && os.Getenv("GOARCH") == "arm64" {
				os.Exit(3)
			}
		case "garbage-output":
			_, _ = os.Stdout.WriteString("これは JSON ではない") // WHY: 書けなくても親には読めない出力として伝わる
			os.Exit(0)
		case "garbage-output-except-darwin":
			if os.Getenv("GOOS") != "darwin" {
				_, _ = os.Stdout.WriteString("これは JSON ではない") // WHY: 書けなくても親には読めない出力として伝わる
				os.Exit(0)
			}
		case "hang":
			stop := make(chan os.Signal, 1)
			signal.Notify(stop, syscall.SIGTERM)
			<-stop
			os.Exit(1)
		}
		os.Exit(runChild(os.Stdin, os.Stdout))
	}
	os.Exit(m.Run())
}

func childExcludedOnDarwinTree() map[string]string {
	return map[string]string{"go.mod": "module sample\n\ngo 1.21\n", "a.go": "package sample\n", "b_windows.go": "package sample\n"}
}

// WHY: 環境変数は親のプロセスに書かず子へ渡す環境として持つので、これらの試験は並列に回せる
func childStarterWith(extra ...string) childStarter {
	return childStarter{exe: childSelfStarter().exe, env: append(os.Environ(), extra...)}
}

func TestFailedChildProcessBecomesLoadViolation(t *testing.T) {
	t.Parallel()
	root := writeFiles(t, map[string]string{"go.mod": "module sample\n\ngo 1.21\n", "x.go": "package sample\n"})
	for name, exe := range map[string]string{"missing": filepath.Join(root, "no-such-binary"), "exits-nonzero": childSelfStarter().exe} {
		got := byRule(childLintWith(childStarter{exe: exe, env: append(os.Environ(), childTestMode+"=exit-nonzero")}, root, DefaultConfig()), loadRule)
		if len(got) != len(childTargets) || !strings.Contains(got[0].Message, "読み込みに失敗") {
			t.Errorf("%s: 子が落ちたら組ごとに [load] が出るはず: %v", name, got)
		}
		for _, target := range childTargets {
			if !childLoadMentions(got, target) {
				t.Errorf("%s: %s/%s の [load] が無い: %v", name, target.goos, target.goarch, got)
			}
		}
	}
}

func childLoadMentions(got []Violation, target childTarget) bool {
	for _, v := range got {
		if strings.Contains(v.Message, "OS "+target.goos+"/"+target.goarch+" ") {
			return true
		}
	}
	return false
}

func TestFailedOtherChildrenBecomeLoadViolations(t *testing.T) {
	t.Parallel()
	got := byRule(childLintWith(childStarterWith(childTestMode+"=exit-nonzero-except-darwin"), writeFiles(t, childExcludedOnDarwinTree()), DefaultConfig()), loadRule)
	if len(got) != 4 {
		t.Fatalf("darwin 以外の4つの子が落ちたら組ごとに [load] が出るはず: %v", got)
	}
	for _, target := range childTargets {
		if want := target.goos != "darwin"; childLoadMentions(got, target) != want {
			t.Errorf("%s/%s の [load]: 出るはずか=%v: %v", target.goos, target.goarch, want, got)
		}
	}
}

func TestFirstChildFailingDoesNotSkipTheOthers(t *testing.T) {
	t.Parallel()
	got := childLintWith(childStarterWith(childTestMode+"=exit-nonzero-only-darwin-arm64"), writeFiles(t, map[string]string{"go.mod": "module sample\n\ngo 1.21\n", "a.go": "package sample\n\nvar n int = \"x\"\n"}), DefaultConfig())
	loads := byRule(got, loadRule)
	if len(loads) != 2 || !childLoadMentions(loads, childTargets[0]) {
		t.Errorf("最初の組だけ落ちたら、その組の [load] 1件に加え、残りの組が読んだ型の誤りが [load] で出るはず: %v", got)
	}
}

func TestUnreadableChildOutputBecomesLoadViolation(t *testing.T) {
	t.Parallel()
	root := writeFiles(t, childExcludedOnDarwinTree())
	got := byRule(childLintWith(childStarterWith(childTestMode+"=garbage-output"), root, DefaultConfig()), loadRule)
	if len(got) != len(childTargets) || !strings.Contains(got[0].Message, "子の出力を読めない") {
		t.Errorf("子の出力が JSON でなければ組ごとに [load] が出るはず: %v", got)
	}
	got = byRule(childLintWith(childStarterWith(childTestMode+"=garbage-output-except-darwin"), root, DefaultConfig()), loadRule)
	if len(got) != 4 || !strings.Contains(got[0].Message, "子の出力を読めない") || !strings.Contains(got[3].Message, "子の出力を読めない") {
		t.Errorf("darwin 以外の子の出力が JSON でなければ組ごとに [load] が出るはず: %v", got)
	}
}

func TestChildThatHangsIsStoppedAndBecomesLoadViolation(t *testing.T) {
	t.Parallel()
	r := childStarterWith(childTestMode + "=hang")
	r.timeout = 300 * time.Millisecond
	got := byRule(childLintWith(r, writeFiles(t, childExcludedOnDarwinTree()), DefaultConfig()), loadRule)
	if len(got) != len(childTargets) || !strings.Contains(got[0].Message, "以内に終わらず止めた") {
		t.Errorf("上限を超えた子は止めて [load] にするはず: %v", got)
	}
}

func childReadTarget(t *testing.T, r childStarter, files map[string]string, target childTarget) childView {
	t.Helper()
	view, err := r.read(writeFiles(t, files), DefaultConfig(), target)
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func TestEachOSIsReadInItsOwnChildProcess(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"go.mod":          "module sample\n\ngo 1.21\n",
		"only_darwin.go":  "package sample\n",
		"only_linux.go":   "package sample\n",
		"only_windows.go": "package sample\n",
	}
	for _, target := range childTargets {
		target := target
		t.Run(target.goos+"-"+target.goarch, func(t *testing.T) {
			t.Parallel()
			view := childReadTarget(t, childStarterWith("GOOS=plan9"), files, target)
			want := "only_" + target.goos + ".go"
			if got := strings.Join(view.Included, "|"); got != want {
				t.Errorf("%s の子が読んだファイルは %s のはず（渡した GOOS で決まる）: %s", target.goos, want, got)
			}
		})
	}
}

func TestChildArchitectureAndCgoDoNotFollowTheParentEnvironment(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"go.mod":       "module sample\n\ngo 1.21\n",
		"a_amd64.go":   "package sample\n",
		"a_arm64.go":   "package sample\n",
		"a_riscv64.go": "package sample\n",
		"c_cgo.go":     "//go:build cgo\n\npackage sample\n",
		"c_nocgo.go":   "//go:build !cgo\n\npackage sample\n",
	}
	for _, target := range childTargets {
		target := target
		t.Run(target.goos+"-"+target.goarch, func(t *testing.T) {
			t.Parallel()
			view := childReadTarget(t, childStarterWith("GOARCH=riscv64", "CGO_ENABLED=1"), files, target)
			want := "a_" + target.goarch + ".go|c_nocgo.go"
			if got := strings.Join(view.Included, "|"); got != want {
				t.Errorf("%s/%s の子が読んだファイルは %s のはず（GOARCH は組で固定・cgo は無効）: %s", target.goos, target.goarch, want, got)
			}
		})
	}
}

func TestChildTypesAndChecksFileExcludedOnSomeArchitectures(t *testing.T) {
	t.Parallel()
	root := writeFiles(t, map[string]string{
		"go.mod":     "module sample\n\ngo 1.21\n",
		"a_amd64.go": "package sample\n\nvar n int\n\nfunc bump() { n++ }\n",
	})
	if got := byRule(childLintWith(childStarterWith("GOARCH=riscv64"), root, DefaultConfig()), "no-mutable-globals"); len(got) != 1 || got[0].Path != "a_amd64.go" {
		t.Errorf("読む組が固定なので、実行した機械の arch に関わらず _amd64.go に規則が当たるはず: %v", got)
	}
}

func TestChildChecksFileOnlyWithoutCgoWhateverTheParentCgoIs(t *testing.T) {
	t.Parallel()
	root := writeFiles(t, map[string]string{
		"go.mod":     "module sample\n\ngo 1.21\n",
		"a_cgo.go":   "//go:build cgo\n\npackage sample\n\nfunc Bump() {}\n",
		"a_nocgo.go": "//go:build !cgo\n\npackage sample\n\nvar counter int\n\nfunc Bump() { counter++ }\n",
		"c.go":       "package sample\n\nfunc init() { Bump() }\n",
	})
	got := childLintWith(childStarterWith("CGO_ENABLED=1"), root, DefaultConfig())
	if len(byRule(got, loadRule)) != 0 || len(byRule(got, "no-mutable-globals")) != 1 {
		t.Errorf("cgo を無効に固定すれば a_nocgo.go だけが読まれ、counter++ が1件止まるはず: %v", got)
	}
}
