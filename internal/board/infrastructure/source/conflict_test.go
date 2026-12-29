//declscope:core

package source

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type diverged struct {
	t               *testing.T
	s               *Source
	origin, project string
}

func (d diverged) git(dir string, args ...string) string {
	d.t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...).CombinedOutput()
	if err != nil {
		d.t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (d diverged) commit(subject string, files map[string]string) {
	d.t.Helper()
	for name, body := range files {
		write(d.t, filepath.Join(d.origin, name), body)
	}
	d.git(d.origin, "add", "-A")
	d.git(d.origin, "commit", "-q", "--allow-empty", "-m", subject)
}

// WHY: 手元は分かれる前に複製する。後で複製すると、取らなくても中身があり fetch を確かめられない
func newDiverged(t *testing.T, start map[string]string) diverged {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	s, project, _ := newLoop(t)
	d := diverged{t: t, s: s, origin: t.TempDir(), project: project}
	d.git(d.origin, "init", "-q", "-b", "main")
	d.commit("始まり", start)
	d.git(d.origin, "clone", "-q", d.origin, project)
	d.git(d.origin, "branch", "pr")
	return d
}

func (d diverged) on(branch string) { d.git(d.origin, "checkout", "-q", branch) }

func (d diverged) heads() (base, head string) {
	return d.git(d.origin, "rev-parse", "main"), d.git(d.origin, "rev-parse", "pr")
}

func (d diverged) read() boardview.PullConflicts {
	d.t.Helper()
	base, head := d.heads()
	got := d.s.Conflicts(base, head, "")
	if !got.Known {
		d.t.Fatal("調べられなかった")
	}
	return got
}

// WHY: 行の間が空いていないと、別の行を直しただけでもぶつかる
func tenLines(first, last string) string { return first + "\n2\n3\n4\n5\n6\n7\n8\n9\n" + last + "\n" }

func (d diverged) both(files ...string) {
	d.t.Helper()
	mine, theirs := map[string]string{}, map[string]string{}
	for _, f := range files {
		mine[f], theirs[f] = tenLines("mine", "10"), tenLines("theirs", "10")
	}
	d.on("pr")
	d.commit("こちらの直し", mine)
	d.on("main")
	d.commit("あちらの直し", theirs)
}

func startWith(files ...string) map[string]string {
	out := map[string]string{}
	for _, f := range files {
		out[f] = tenLines("1", "10")
	}
	return out
}

func spot(path string) boardview.ConflictFile {
	return boardview.ConflictFile{Path: path, Mine: []string{"こちらの直し"}, Theirs: []string{"あちらの直し"}}
}

func noSpots() boardview.PullConflicts {
	return boardview.PullConflicts{Known: true, Files: []boardview.ConflictFile{}}
}

func TestConflictsNameTheFilesOfARealMerge(t *testing.T) {
	for name, c := range map[string]struct {
		files     []string
		want      []string
		more, doc int
	}{
		"同じ行":      {files: []string{"same.txt"}, want: []string{"same.txt"}},
		"型に読める名":   {files: []string{"a[1]*.txt"}, want: []string{"a[1]*.txt"}},
		"日本語の名":    {files: []string{"保存/画面.txt"}, want: []string{"保存/画面.txt"}},
		"文書だけ":     {files: []string{"README.md", "docs/B.MD"}, want: []string{}, doc: 2},
		"6件以上":     {files: []string{"1", "2", "3", "4", "5", "6", "7", "x.md"}, want: []string{"1", "2", "3", "4", "5"}, more: 2, doc: 1},
		"フォルダの中と根": {files: []string{"index.ts", "src/a/index.ts"}, want: []string{"index.ts", "src/a/index.ts"}},
	} {
		t.Run(name, func(t *testing.T) {
			d := newDiverged(t, startWith(c.files...))
			d.both(c.files...)
			want := noSpots()
			want.More, want.Documents = c.more, c.doc
			for _, n := range c.want {
				want.Files = append(want.Files, spot(n))
			}
			if got := d.read(); !reflect.DeepEqual(got, want) {
				t.Fatalf("%+v", got)
			}
		})
	}
}

func TestConflictTitlesComeOnlyFromTheFileItselfEvenBelowTheRoot(t *testing.T) {
	const file, alike = "sub/a[1]*.txt", "sub/a1x.txt"
	d := newDiverged(t, startWith(file, alike, "top.txt"))
	d.on("pr")
	d.commit("似た名の直し", map[string]string{alike: tenLines("mine", "10")})
	d.both(file, "top.txt")
	root := filepath.Dir(d.project)
	write(t, settings.Pinned(filepath.Join(root, "harness")), "reports-dir: "+root+"\nproject-dir: "+filepath.Join(d.project, "sub")+"\n")
	if got := d.read(); !reflect.DeepEqual(got.Files, []boardview.ConflictFile{spot("a[1]*.txt"), spot("../top.txt")}) {
		t.Fatalf("%+v", got.Files)
	}
}

func TestConflictsWithoutAClashAreReadAndEmpty(t *testing.T) {
	d := newDiverged(t, startWith("same.txt"))
	d.on("pr")
	d.commit("こちらの直し", map[string]string{"same.txt": tenLines("mine", "10")})
	d.on("main")
	d.commit("あちらの直し", map[string]string{"same.txt": tenLines("1", "theirs")})
	if got := d.read(); !reflect.DeepEqual(got, noSpots()) {
		t.Fatalf("%+v", got)
	}
}

func TestConflictsWithAFileThatTheBaseDeleted(t *testing.T) {
	d := newDiverged(t, startWith("gone.txt"))
	d.on("pr")
	d.commit("こちらの直し", map[string]string{"gone.txt": tenLines("mine", "10")})
	d.on("main")
	d.git(d.origin, "rm", "-q", "gone.txt")
	d.commit("あちらの直し", nil)
	if got := d.read(); !reflect.DeepEqual(got.Files, []boardview.ConflictFile{spot("gone.txt")}) {
		t.Fatalf("%+v", got.Files)
	}
}

func TestConflictsWithAFileThatTheBaseRenamed(t *testing.T) {
	d := newDiverged(t, startWith("old.txt"))
	d.on("pr")
	d.commit("こちらの直し", map[string]string{"old.txt": tenLines("mine", "10")})
	d.on("main")
	d.git(d.origin, "mv", "old.txt", "new.txt")
	d.commit("あちらの直し", map[string]string{"new.txt": tenLines("theirs", "10")})
	// WHY: 名前を変えた後の名で聞くので、こちらが古い名に積んだコミットは当たらない
	want := []boardview.ConflictFile{{Path: "new.txt", Mine: []string{}, Theirs: []string{"あちらの直し"}}}
	if got := d.read(); !reflect.DeepEqual(got.Files, want) {
		t.Fatalf("%+v", got.Files)
	}
}

func TestConflictTitlesComeFromMergedPullsAndStopAtThree(t *testing.T) {
	d := newDiverged(t, startWith("same.txt"))
	d.on("pr")
	for _, n := range []string{"1", "2", "3", "4"} {
		d.commit("こちら"+n, map[string]string{"same.txt": tenLines("mine"+n, "10")})
	}
	d.on("main")
	d.commit("古い直し", map[string]string{"same.txt": tenLines("a", "10")})
	d.commit("`x/y.go`", map[string]string{"same.txt": tenLines("b", "10")})
	merge := func(branch, value string, message ...string) {
		d.git(d.origin, "checkout", "-q", "-b", branch)
		d.commit("枝の中の直し", map[string]string{"same.txt": tenLines(value, "10")})
		d.on("main")
		args := append(make([]string, 0, 4+2*len(message)), "merge", "-q", "--no-ff", branch)
		for _, m := range message {
			args = append(args, "-m", m)
		}
		d.git(d.origin, args...)
	}
	merge("one", "c", "Merge pull request #12 from o/one", "保存を直す\n2行目")
	merge("two", "theirs", "Merge pull request #13 from o/two")
	got := d.read()
	mine, theirs := []string{"こちら4", "こちら3", "こちら2"}, []string{"題の無いもの（#13）", "保存を直す（#12）", "………"}
	want := []boardview.ConflictFile{{Path: "same.txt", Mine: mine, Theirs: theirs}}
	if !reflect.DeepEqual(got.Files, want) {
		t.Fatalf("%+v", got.Files)
	}
}

func TestConflictsChangeNothingInADirtyProject(t *testing.T) {
	for name, fetched := range map[string]bool{"FETCH_HEAD が無い": false, "FETCH_HEAD がある": true} {
		t.Run(name, func(t *testing.T) {
			d := newDiverged(t, startWith("same.txt", "other.txt"))
			if fetched {
				d.git(d.project, "fetch", "-q", "origin")
			}
			d.both("same.txt")
			write(t, filepath.Join(d.project, "other.txt"), "直した物\n")
			write(t, filepath.Join(d.project, "staged.txt"), "足した物\n")
			d.git(d.project, "add", "staged.txt")
			write(t, filepath.Join(d.project, "loose.txt"), "まだ足していない物\n")
			seen := func() []string {
				t.Helper()
				out := []string{d.git(d.project, "status", "--porcelain"), d.git(d.project, "for-each-ref"), d.git(d.project, "rev-parse", "HEAD")}
				for _, file := range []string{".git/FETCH_HEAD", "same.txt", "other.txt", "staged.txt", "loose.txt"} {
					raw, err := os.ReadFile(filepath.Join(d.project, file))
					if err != nil {
						out = append(out, file+" が無い")
						continue
					}
					out = append(out, file+" "+string(raw))
				}
				return out
			}
			before := seen()
			if got := d.read(); len(got.Files) != 1 {
				t.Fatalf("%+v", got)
			}
			if after := seen(); !reflect.DeepEqual(before, after) {
				t.Fatalf("変わった\n%q\n%q", before, after)
			}
		})
	}
}

func TestConflictsAreUnknownForACommitThatCannotBeHad(t *testing.T) {
	d := newDiverged(t, startWith("same.txt"))
	d.both("same.txt")
	base, head := d.heads()
	trace := filepath.Join(t.TempDir(), "trace")
	t.Setenv("GIT_TRACE", trace)
	for _, bad := range []string{"", "HEAD", "main", "-n1", "--upload-pack=touch", "abc"} {
		if d.s.Conflicts(bad, head, "").Known {
			t.Errorf("取り込む先 %q を調べた", bad)
		}
		if d.s.Conflicts(base, bad, "").Known {
			t.Errorf("PR の先頭 %q を調べた", bad)
		}
	}
	if raw, err := os.ReadFile(trace); err == nil {
		t.Fatalf("形の違う番号で git を起こした: %s", raw)
	}
	if d.s.Conflicts(strings.Repeat("f", 40), head, "").Known {
		t.Error("origin に無い番号を調べた")
	}
}

func TestConflictsAreUnknownWithAnOldSlowOrMissingGit(t *testing.T) {
	d := newDiverged(t, startWith("same.txt"))
	d.both("same.txt")
	base, head := d.heads()
	found, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	path := os.Getenv("PATH")
	fake := func(script string) string {
		bin := t.TempDir()
		write(t, filepath.Join(bin, "git"), "#!/bin/sh\n"+script+"\n")
		if err := os.Chmod(filepath.Join(bin, "git"), 0o700); err != nil {
			t.Fatal(err)
		}
		return bin + string(os.PathListSeparator) + path
	}
	pidFile := filepath.Join(t.TempDir(), "child")
	for name, at := range map[string]string{
		"古い版":     fake(`case "$*" in *merge-tree*) echo "unknown option" >&2; exit 129;; esac; exec "` + found + `" "$@"`),
		"題を聞けない":  fake(`case "$*" in *" log "*) exit 128;; esac; exec "` + found + `" "$@"`),
		"git が無い": t.TempDir(),
		"時間切れ":    fake("PATH=/bin:/usr/bin; sleep 30 & echo $! > '" + pidFile + "'; wait"),
	} {
		t.Setenv("PATH", at)
		start := clock.Now()
		if got := d.s.Conflicts(base, head, ""); got.Known || got.Files == nil || len(got.Files) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
		if spent := clock.Now().Since(start); spent > domain.Span(15*time.Second/time.Millisecond) {
			t.Errorf("%s: 止まった %d", name, spent)
		}
	}
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	child := strings.TrimSpace(string(raw))
	// WHY: PATH は替え玉のままなので、絶対の場所で呼ぶ
	alive := func() bool { return exec.Command("/bin/kill", "-0", child).Run() == nil }
	t.Cleanup(func() {
		if alive() {
			_ = exec.Command("/bin/kill", "-9", child).Run() // WHY: 見た直後に自分で終わると失敗するが、残らなければよい
		}
	})
	for i := 0; i < 100; i++ {
		if !alive() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Errorf("時間切れの後も、git が起こした子 %s が残っている", child)
}

func TestPullsCarryTheHeadOfTheBaseAndLiveWithoutIt(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.say(node("1", "OPEN", "CONFLICTING", "null", `"baseRef":{"target":{"oid":"def","committedDate":"2026-01-05T00:00:00Z"}},`),
		node("2", "OPEN", "CONFLICTING", "null", `"baseRef":null,`),
		node("3", "OPEN", "CONFLICTING", "null", `"baseRef":{"target":null},`))
	found, ok := (&GitHub{}).Pulls("owner/name", []int{1, 2, 3})
	if !ok || len(found) != 3 {
		t.Fatalf("%v %+v", ok, found)
	}
	at := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC).UnixMilli()
	if first := found[0]; first.BaseHead != "def" || first.BaseAt == nil || *first.BaseAt != at {
		t.Fatalf("%+v", first)
	}
	for _, one := range found[1:] {
		if one.BaseHead != "" || one.BaseAt != nil {
			t.Errorf("取り込む先の無い PR: %+v", one)
		}
	}
	if calls := gh.asked(); !strings.Contains(calls[0], "baseRef{target{oid ... on Commit{committedDate}}}") {
		t.Fatalf("%q", calls)
	}
}

func TestAFoundLoopCanBeAskedForConflicts(t *testing.T) {
	isolate(t, "exit 1")
	config := put(t, t.TempDir(), "one", "")
	list := (&Finder{Configs: []string{config}, Log: io.Discard}).List()
	if len(list) != 1 || list[0].Conflicts == nil {
		t.Fatalf("%+v", list)
	}
}
