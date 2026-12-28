//declscope:core

package source

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
)

// WHY: 利用者の設定と gh を差し替えないと、試験が端末の設定を読み GitHub へ問い合わせる
func isolate(t *testing.T, gh string) (configHome string) {
	t.Helper()
	bin, configHome := t.TempDir(), t.TempDir()
	write(t, filepath.Join(bin, "gh"), "#!/bin/sh\n"+gh+"\n")
	if err := os.Chmod(filepath.Join(bin, "gh"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("XDG_CONFIG_HOME", configHome)
	return configHome
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(body), 0o600)); err != nil {
		t.Fatal(err)
	}
}

// WHY: 記録のフォルダは settings が決める。試験が別に組み立てると、並ぶ条件を確かめられない
func put(t *testing.T, root, name, extra string) (config string) {
	t.Helper()
	dir := filepath.Join(root, name)
	config = filepath.Join(dir, "config.yaml")
	body := "reports-dir: " + dir + "\nproject-dir: " + filepath.Join(dir, "project-"+name) + "\n"
	write(t, config, body+extra)
	given, err := settings.Read(config)
	if err != nil {
		t.Fatal(err)
	}
	write(t, settings.Pinned(given.Loop), body+"loop-name: 写しの名\n")
	line, err := recordfile.EncodeLine(domain.NewLoopStartedEntry(1, "go-2", "digest", 1))
	if err != nil {
		t.Fatal(err)
	}
	write(t, settings.Record(given.Loop), string(line)+"\n")
	if err := os.MkdirAll(filepath.Join(dir, "project-"+name), 0o700); err != nil {
		t.Fatal(err)
	}
	return config
}

func origin(t *testing.T, config, url string) {
	t.Helper()
	project := filepath.Join(filepath.Dir(config), "project-"+filepath.Base(filepath.Dir(config)))
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", url}} {
		if out, err := exec.Command("git", append([]string{"-C", project}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
}

func projects(list []boardview.LoopSource) []string {
	out := make([]string, 0, len(list))
	for _, l := range list {
		out = append(out, filepath.Base(filepath.Dir(l.Config)))
	}
	return out
}

func TestOnlyFoldersWithAReadableConfigAndARecordAreListedOnEveryRead(t *testing.T) {
	isolate(t, "exit 1")
	root := t.TempDir()
	a := put(t, root, "a", "")
	write(t, filepath.Join(root, "broken", "config.yaml"), ":\n\t-")
	write(t, filepath.Join(root, "old", "config.yaml"), "reports-dir: "+filepath.Join(root, "old")+"\nproject-dir: /p\n")
	write(t, filepath.Join(root, "memo", "note.txt"), "x")
	var log bytes.Buffer
	f := &Finder{Dirs: []string{root}, Configs: []string{a}, Log: &log}
	if got := projects(f.List()); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("並ぶループ %v", got)
	}
	put(t, root, "b", "")
	list := f.List()
	if got := projects(list); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("増えた後 %v", got)
	}
	if len(list[0].Loop.Key) != 12 || list[0].Loop.Key == list[1].Loop.Key {
		t.Fatalf("key %q %q", list[0].Loop.Key, list[1].Loop.Key)
	}
	if log.Len() != 0 {
		t.Fatalf("飛ばすフォルダは黙る: %s", log.String())
	}
}

func TestLoopNameComesFromTheGivenConfigAndALocalRepoIsNamedByItsFolder(t *testing.T) {
	isolate(t, "exit 1")
	root := t.TempDir()
	a := put(t, root, "a", "loop-name: 字の読み取りを良くする\n")
	put(t, root, "b", "")
	f := &Finder{Dirs: []string{root}, Log: &bytes.Buffer{}}
	list := f.List()
	named, unnamed := list[0].Loop, list[1].Loop
	if named.Name == nil || *named.Name != "字の読み取りを良くする" || unnamed.Name != nil {
		t.Fatalf("名 %v %v", named.Name, unnamed.Name)
	}
	if !strings.HasPrefix(named.Repo.ID, "local:") || len(named.Repo.ID) != len("local:")+12 || named.Repo.Name != "project-a" || named.Project != named.Repo {
		t.Fatalf("GitHub でないリポジトリ %+v %+v", named.Repo, named.Project)
	}
	write(t, a, "reports-dir: "+filepath.Join(root, "a")+"\nproject-dir: "+filepath.Join(root, "a", "project-a")+"\nloop-name: 替えた名\n")
	if got := f.List()[0].Loop.Name; got == nil || *got != "替えた名" {
		t.Fatalf("始めた後に替えた名 %v", got)
	}
}

func TestALoopTalksOnlyWhenTheAgentItStartedWithTakesTheArgumentsOfClaude(t *testing.T) {
	isolate(t, "exit 1")
	root := t.TempDir()
	for name, c := range map[string]struct {
		started string
		want    bool
	}{
		"usual":   {"", true},
		"other":   {"codex exec", false},
		"wrapped": {"/b/claude-headless -p", true},
		"named":   {"/b/robot run\n    claude-compatible: [robot]", true},
	} {
		config := put(t, root, name, "")
		given, err := settings.Read(config)
		if err != nil {
			t.Fatal(err)
		}
		body, err := os.ReadFile(config)
		if err != nil {
			t.Fatal(err)
		}
		// WHY: 渡す設定は既定の claude のまま。写しだけを替えないと、どちらで決めたかを見分けられない
		write(t, settings.Pinned(given.Loop), string(body)+"harness:\n  runner:\n    command: "+c.started+"\n")
		if got := (&Finder{Configs: []string{config}, Log: &bytes.Buffer{}}).List()[0].Loop.Talks; got != c.want {
			t.Errorf("%q で始めたループ: 会話 %v（%v のはず）", c.started, got, c.want)
		}
	}
}

func TestAConfigThatBreaksLaterKeepsItsNameAndIsReportedOnce(t *testing.T) {
	isolate(t, "exit 1")
	root := t.TempDir()
	a := put(t, root, "a", "loop-name: 甲\n")
	b := put(t, root, "b", "")
	var log bytes.Buffer
	f := &Finder{Dirs: []string{root}, Log: &log}
	before := f.List()[0].Loop
	write(t, a, ":\n\t-")
	given, err := settings.Read(b)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(os.Remove(settings.Pinned(given.Loop))); err != nil {
		t.Fatal(err)
	}
	for range [3]int{} {
		list := f.List()
		if len(list) != 2 || list[0].Loop.Repo != before.Repo || list[0].Loop.Name == nil || *list[0].Loop.Name != "甲" {
			t.Fatalf("読めなくなったループ %+v", list)
		}
		for _, l := range list {
			if _, err := l.Read(); err == nil {
				t.Fatal("読めないはずのループが読めた")
			}
		}
	}
	if n := strings.Count(log.String(), "ループを読めない:"); n != 2 {
		t.Fatalf("ループごとに理由を1回: %d 回 %s", n, log.String())
	}
}

func TestUserConfigGivesTheFoldersAndTheProjectNames(t *testing.T) {
	home := isolate(t, "exit 1")
	user := filepath.Join(home, "improvement-loop", "board.json")
	var log bytes.Buffer
	f := &Finder{Log: &log}
	if err := f.Check(); !errors.Is(err, ErrNoLoops) || log.Len() != 0 {
		t.Fatalf("利用者の設定が無い: %v %s", err, log.String())
	}
	write(t, user, "{")
	for range [2]int{} {
		if err := f.Check(); !errors.Is(err, ErrNoLoops) {
			t.Fatalf("壊れた利用者の設定: %v", err)
		}
	}
	if strings.Count(log.String(), "\n") != 1 {
		t.Fatalf("壊れた理由は1回: %q", log.String())
	}
	root := t.TempDir()
	a := put(t, root, "a", "")
	origin(t, a, "git@github.com:o/app.git")
	write(t, user, `{"loops":["`+root+`"],"later":1,"repos":{"o/app":{"project":"おうちアプリ","approve":true}}}`)
	if err := f.Check(); err != nil {
		t.Fatal(err)
	}
	want := boardview.Label{ID: "おうちアプリ", Name: "おうちアプリ"}
	if list := f.List(); len(list) != 1 || list[0].Loop.Project != want || list[0].Loop.Repo != (boardview.Label{ID: "o/app", Name: "app"}) {
		t.Fatalf("利用者の設定のループ: %+v", list)
	}
	write(t, user, `{"loops":["`+filepath.Join(root, "none")+`"]}`)
	if err := f.Check(); err == nil || errors.Is(err, ErrNoLoops) {
		t.Fatalf("無いフォルダ: %v", err)
	}
	if err := (&Finder{Dirs: []string{filepath.Join(root, "none")}, Log: &log}).Check(); err == nil {
		t.Fatal("--loops の無いフォルダを通した")
	}
}

func TestAnUnreadableRecordLeavesTheOtherLoopsReadable(t *testing.T) {
	isolate(t, "exit 1")
	root := t.TempDir()
	a := put(t, root, "a", "")
	put(t, root, "b", "")
	f := &Finder{Dirs: []string{root}, Log: &bytes.Buffer{}}
	f.List()
	given, err := settings.Read(a)
	if err != nil {
		t.Fatal(err)
	}
	record := settings.Record(given.Loop)
	if err := errors.Join(os.Remove(record), os.Mkdir(record, 0o700)); err != nil {
		t.Fatal(err)
	}
	list := f.List()
	_, errA := list[0].Read()
	snap, errB := list[1].Read()
	if len(list) != 2 || errA == nil || errB != nil || len(snap.Entries) != 1 {
		t.Fatalf("%d 件 %v %v", len(list), errA, errB)
	}
}

func TestAnUnchangedRecordIsNotReadAgain(t *testing.T) {
	isolate(t, "exit 1")
	config := put(t, t.TempDir(), "a", "")
	f := &Finder{Configs: []string{config}, Log: &bytes.Buffer{}}
	read := func() []domain.Entry {
		t.Helper()
		snap, err := f.List()[0].Read()
		if err != nil || len(snap.Entries) == 0 {
			t.Fatal(err)
		}
		return snap.Entries
	}
	first := read()
	if again := read(); &again[0] != &first[0] {
		t.Fatal("変わらない記録を読み直した")
	}
	given, err := settings.Read(config)
	if err != nil {
		t.Fatal(err)
	}
	record := settings.Record(given.Loop)
	body, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	line, err := recordfile.EncodeLine(domain.NewBootedEntry(2, true))
	if err != nil {
		t.Fatal(err)
	}
	write(t, record, string(body)+string(line)+"\n")
	if grown := read(); len(grown) != 2 {
		t.Fatalf("増えた記録を読み直さない: %d", len(grown))
	}
}

func TestTheGitHubNameIsAskedOnceAnHourAndAFailureKeepsTheLastNameForTenMinutes(t *testing.T) {
	calls := filepath.Join(t.TempDir(), "calls")
	answer := filepath.Join(t.TempDir(), "answer")
	isolate(t, `echo "$@" >> "`+calls+`"; cat "`+answer+`"`)
	asked := func() int {
		raw, _ := os.ReadFile(calls) // WHY: 無ければ0回
		return strings.Count(string(raw), "repo view o/old --json nameWithOwner\n")
	}
	g := &githubNames{}
	of := func(want string, count int) {
		t.Helper()
		if got := g.of(context.Background(), "o/old"); got != want || asked() != count {
			t.Fatalf("名 %q・%d 回（%q・%d 回のはず）", got, asked(), want, count)
		}
	}
	write(t, answer, "not json")
	of("o/old", 1)
	of("o/old", 1)
	g.known["o/old"].until -= domain.Instant(9 * domain.Minute)
	of("o/old", 1)
	g.known["o/old"].until -= domain.Instant(domain.Minute)
	write(t, answer, `{"nameWithOwner":"p/new"}`)
	of("p/new", 2)
	of("p/new", 2)
	g.known["o/old"].until -= domain.Instant(59 * domain.Minute)
	of("p/new", 2)
	g.known["o/old"].until -= domain.Instant(domain.Minute)
	write(t, answer, "not json")
	of("p/new", 3)
	of("p/new", 3)
	g.known["o/old"].until -= domain.Instant(10 * domain.Minute)
	write(t, answer, `{"nameWithOwner":"p/newer"}`)
	of("p/newer", 4)
}

func keyOfOnly(t *testing.T, f *Finder) string {
	t.Helper()
	list := f.List()
	if len(list) != 1 {
		t.Fatalf("%d 件", len(list))
	}
	return list[0].Loop.Key
}

func TestTheKeyFollowsTheLoopFolderTheConfigPointsAt(t *testing.T) {
	isolate(t, "exit 1")
	root := t.TempDir()
	a := put(t, root, "a", "")
	put(t, root, "b", "")
	f := &Finder{Configs: []string{a}, Log: &bytes.Buffer{}}
	before := keyOfOnly(t, f)
	if again := keyOfOnly(t, f); again != before {
		t.Fatalf("何も替えないのに key が替わる: %q %q", before, again)
	}
	write(t, a, "reports-dir: "+filepath.Join(root, "b")+"\nproject-dir: "+filepath.Join(root, "a", "project-a")+"\n")
	after := keyOfOnly(t, f)
	if after == before {
		t.Fatalf("別のループなのに key が同じ: %q", after)
	}
	if again := keyOfOnly(t, f); again != after {
		t.Fatalf("何も替えないのに key が替わる: %q %q", after, again)
	}
}

func TestSwitchingToAnotherLoopOfTheSameSizeAndTimeReadsItsRecord(t *testing.T) {
	isolate(t, "exit 1")
	root := t.TempDir()
	a, b := put(t, root, "a", ""), put(t, root, "b", "")
	record := func(config string) string {
		t.Helper()
		given, err := settings.Read(config)
		if err != nil {
			t.Fatal(err)
		}
		return settings.Record(given.Loop)
	}
	first, second := record(a), record(b)
	line, err := recordfile.EncodeLine(domain.NewLoopStartedEntry(2, "go-2", "digest", 1))
	if err != nil {
		t.Fatal(err)
	}
	write(t, second, string(line)+"\n")
	at := time.Unix(1_000_000, 0).UTC()
	if err := errors.Join(os.Chtimes(first, at, at), os.Chtimes(second, at, at)); err != nil {
		t.Fatal(err)
	}
	one, errOne := os.Stat(first)
	two, errTwo := os.Stat(second)
	if err := errors.Join(errOne, errTwo); err != nil || one.Size() != two.Size() {
		t.Fatalf("大きさがそろわない: %v", err)
	}
	f := &Finder{Configs: []string{a}, Log: &bytes.Buffer{}}
	read := func(want domain.Instant) {
		t.Helper()
		snap, err := f.List()[0].Read()
		if err != nil || len(snap.Entries) != 1 || snap.Entries[0].At() != want {
			t.Fatalf("%v の記録のはず: %+v %v", want, snap.Entries, err)
		}
	}
	read(1)
	write(t, a, "reports-dir: "+filepath.Join(root, "b")+"\nproject-dir: "+filepath.Join(root, "a", "project-a")+"\n")
	read(2)
}

// WHY: 権限で読めなくすると root では読めてしまうので、自分を指す symlink にする
func unreadableByItself(t *testing.T, path string) {
	t.Helper()
	if err := errors.Join(os.RemoveAll(path), os.Symlink(path, path)); err != nil {
		t.Fatal(err)
	}
}

func TestALoopThatBecomesUnreadableStaysUntilItIsGoneOrNoLongerAsked(t *testing.T) {
	home := isolate(t, "exit 1")
	user := filepath.Join(home, "improvement-loop", "board.json")
	root := filepath.Join(t.TempDir(), "loops")
	a, b, c := put(t, root, "a", ""), put(t, root, "b", ""), put(t, root, "c", "")
	write(t, user, `{"loops":["`+root+`"]}`)
	f := &Finder{Log: &bytes.Buffer{}}
	f.List()
	listed := func(want []string, broken int) {
		t.Helper()
		list := f.List()
		failed := 0
		for _, l := range list {
			if _, err := l.Read(); err != nil {
				failed++
			}
		}
		if got := projects(list); !slices.Equal(got, want) || failed != broken {
			t.Fatalf("%v・読めない %d（%v・%d のはず）", got, failed, want, broken)
		}
	}
	given, err := settings.Read(b)
	if err != nil {
		t.Fatal(err)
	}
	unreadableByItself(t, a)
	unreadableByItself(t, settings.Record(given.Loop))
	unreadableByItself(t, filepath.Dir(c))
	never := filepath.Join(root, "never", "config.yaml")
	write(t, never, "")
	unreadableByItself(t, never)
	listed([]string{"a", "b", "c"}, 3)
	if err := os.Remove(a); err != nil {
		t.Fatal(err)
	}
	listed([]string{"b", "c"}, 2)
	unreadableByItself(t, root)
	listed([]string{"b", "c"}, 2)
	write(t, user, `{"loops":[]}`)
	listed([]string{}, 0)
}

func TestWaitingForGitHubNamesInOneReadShareOneLimit(t *testing.T) {
	isolate(t, "exit 1")
	if githubLimit != 3*time.Second {
		t.Fatalf("上限 %s", githubLimit)
	}
	root := t.TempDir()
	for _, name := range []string{"a", "b", "c"} {
		origin(t, put(t, root, name, ""), "git@github.com:o/"+name+".git")
	}
	f := &Finder{Dirs: []string{root}, Log: &bytes.Buffer{}}
	var deadlines []time.Time
	f.github.ask = func(ctx context.Context, _ string) (string, bool) {
		d, ok := ctx.Deadline()
		if !ok {
			t.Fatal("締め切りが無い")
		}
		deadlines = append(deadlines, d)
		return "", false
	}
	limitFromNow := func() time.Time {
		ctx, cancel := context.WithTimeout(context.Background(), githubLimit)
		defer cancel()
		d, _ := ctx.Deadline()
		return d
	}
	read := func() time.Time {
		t.Helper()
		deadlines, f.github.known = nil, nil
		earliest := limitFromNow()
		f.List()
		latest := limitFromNow()
		if len(deadlines) != 3 || deadlines[1] != deadlines[0] || deadlines[2] != deadlines[0] {
			t.Fatalf("1回の読みの締め切りは1つ: %v", deadlines)
		}
		if deadlines[0].Before(earliest) || deadlines[0].After(latest) {
			t.Fatalf("読みを始めてから %s のはず: %v（%v〜%v）", githubLimit, deadlines[0], earliest, latest)
		}
		return deadlines[0]
	}
	if first, next := read(), read(); !next.After(first) {
		t.Fatalf("次の読みは新しい締め切り: %v %v", first, next)
	}
}

func TestNoGitHubNameIsAskedAfterTheDeadlineNorCountedAsAFailure(t *testing.T) {
	calls := 0
	g := &githubNames{ask: func(context.Context, string) (string, bool) {
		calls++
		return "p/new", true
	}}
	past, cancel := context.WithDeadline(context.Background(), time.Unix(0, 0).UTC())
	defer cancel()
	of := func(ctx context.Context, want string, count int) {
		t.Helper()
		if got := g.of(ctx, "o/old"); got != want || calls != count {
			t.Fatalf("名 %q・%d 回（%q・%d 回のはず）", got, calls, want, count)
		}
	}
	of(past, "o/old", 0)
	of(context.Background(), "p/new", 1)
	g.known["o/old"].until = 0
	of(past, "p/new", 1)
	of(context.Background(), "p/new", 2)
}

func TestASlowGitHubNameIsGivenUp(t *testing.T) {
	isolate(t, `echo '{"nameWithOwner":"p/new"}'`)
	var asked []string
	g := &githubNames{ask: func(ctx context.Context, slug string) (string, bool) {
		asked = append(asked, slug)
		<-ctx.Done()
		return "", false
	}}
	read := func(ctx context.Context, want []string) {
		t.Helper()
		asked = nil
		for _, slug := range []string{"o/a", "o/b", "o/c"} {
			g.of(ctx, slug)
		}
		if !slices.Equal(asked, want) {
			t.Fatalf("聞いた相手 %v（%v のはず）", asked, want)
		}
	}
	short, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	read(short, []string{"o/a"})
	// WHY: 締め切りを渡さずに gh を起こすと、遅い gh を打ち切れない
	if full, ok := viewRepo(short, "o/a"); ok {
		t.Fatalf("締め切りの後の gh の答え %q", full)
	}
	g.ask = func(_ context.Context, slug string) (string, bool) {
		asked = append(asked, slug)
		return "", false
	}
	read(context.Background(), []string{"o/b", "o/c"})
}

func TestTheSameConfigThroughASymlinkIsListedOnce(t *testing.T) {
	isolate(t, "exit 1")
	parent := t.TempDir()
	root, link := filepath.Join(parent, "loops"), filepath.Join(parent, "z-link")
	a := put(t, root, "a", "")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	listed := func(f *Finder, want string) {
		t.Helper()
		f.Log = &bytes.Buffer{}
		if list := f.List(); len(list) != 1 || list[0].Config != want {
			t.Fatalf("%s の1件のはず: %+v", want, list)
		}
	}
	listed(&Finder{Dirs: []string{link, root}}, a)
	through := filepath.Join(link, "a", "config.yaml")
	listed(&Finder{Configs: []string{through}, Dirs: []string{root}}, through)
}
