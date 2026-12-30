//declscope:core

package loopfolder

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"

	"github.com/sogengineer/improvement-loop-skills/internal/distribution/application"
	"github.com/sogengineer/improvement-loop-skills/internal/distribution/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	record "github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
)

func newFolder(t *testing.T) (application.LoopFolder, string, string) {
	t.Helper()
	home, project := t.TempDir(), t.TempDir()
	names := RuleNames{Comments: "implement-with-evidence/references/comment-policy.md", Screens: "ui-audit/references/ui-design-principles.md"}
	return NewLoopFolder(home, os.DirFS(filepath.Join("..", "..", "..", "..", "skills")), names), home, project
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func newPlan(t *testing.T, f application.LoopFolder, project string) application.Plan {
	t.Helper()
	reports, config, err := f.Place("o/app")
	if err != nil {
		t.Fatal(err)
	}
	return application.Plan{Repo: "o/app", Project: project, MainBranch: "main", Summary: "家計簿の: アプリ\nの続き", Agent: "claude -p --permission-mode auto",
		Reports: reports, Config: config, Prepare: domain.NewCommand("npm ci", ""), Check: domain.NewCommand(`npm run check -- "a: b"`, ""),
		Rounds: 3, Themes: 2, Language: message.Japanese}
}

func create(t *testing.T, f application.LoopFolder, p application.Plan) {
	t.Helper()
	draft, err := f.Draft(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Write(draft); err != nil {
		t.Fatal(err)
	}
}

func TestAWrittenConfigIsReadBackAndItsRulesAreUsable(t *testing.T) {
	f, home, project := newFolder(t)
	write(t, filepath.Join(project, "CLAUDE.md"), "x")
	p := newPlan(t, f, project)
	create(t, f, p)
	s, err := settings.Read(p.Config)
	if err != nil {
		t.Fatal(err)
	}
	if s.Project != project || s.Prefix != "app-" || s.CheckCommand != p.Check.Line() || s.PrepareCommand != "npm ci" || s.BaselineCheck ||
		!s.FormalCheck || s.Agent != p.Agent || s.Rounds != 3 || s.ThemesPerRound != 2 || s.Worktrees != filepath.Join(home, "agent-worktrees") {
		t.Fatalf("%+v", s)
	}
	body := read(t, p.Config)
	for _, want := range []string{"# 改善ループの設定", "repo: o/app", "agents-file: CLAUDE.md", "家計簿の: アプリ の続き", "baseline-check: false", "formal-check: auto"} {
		if !strings.Contains(body, want) {
			t.Errorf("%q が無い:\n%s", want, body)
		}
	}
	for _, unwanted := range []string{"build-command", "second-opinion-command"} {
		if strings.Contains(body, unwanted) {
			t.Errorf("空の値を書いた %s:\n%s", unwanted, body)
		}
	}
	screens := read(t, filepath.Join(home, "agent-reports", "app-rules", "ui-design-principles.md"))
	_, exceptions, found := strings.Cut(screens, "## プロジェクトの例外")
	if !found || strings.Contains(exceptions, "<画面>") || !strings.Contains(exceptions, "\nなし\n") || !strings.Contains(exceptions, "agents-file") {
		t.Fatalf("例外の節: %s", exceptions)
	}
	if info, err := os.Stat(p.Config); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("設定の権限 %v %v", info.Mode(), err)
	}
	for _, dir := range []string{p.Reports, filepath.Join(p.Reports, "requests")} {
		if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0o700 {
			t.Fatalf("フォルダの権限 %s %v", dir, err)
		}
	}
}

func TestRulesOfTheProjectAreUsedAndExistingOnesAreKept(t *testing.T) {
	f, home, project := newFolder(t)
	own := filepath.Join(project, ".claude", "comment-policy.md")
	kept := filepath.Join(home, "agent-reports", "app-rules", "ui-design-principles.md")
	write(t, own, "自分の決まり")
	write(t, kept, "直した原則")
	p := newPlan(t, f, project)
	create(t, f, p)
	if read(t, kept) != "直した原則" || !strings.Contains(read(t, p.Config), "comment-policy-file: "+own) {
		t.Fatalf("前の決まりを使わない:\n%s", read(t, p.Config))
	}
}

func TestTheNextNumberFollowsTheLargest(t *testing.T) {
	f, home, _ := newFolder(t)
	for _, name := range []string{"app-2", "app-10", "app-rules", "apple-30"} {
		write(t, filepath.Join(home, "agent-reports", name, "x"), "")
	}
	if reports, _, err := f.Place("o/app"); err != nil || filepath.Base(reports) != "app-11" {
		t.Fatalf("%s %v", reports, err)
	}
}

func TestAValueTheGuardsRefuseStopsBeforeAnythingIsWritten(t *testing.T) {
	f, home, _ := newFolder(t)
	p := newPlan(t, f, "relative/path")
	if _, err := f.Draft(p); !errors.Is(err, errRefusedByGuards) {
		t.Fatalf("断らない %v", err)
	}
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatalf("何か作った %v %v", entries, err)
	}
}

func previousConfig(home, project string) (string, string) {
	old := filepath.Join(home, "agent-reports", "app-1")
	return filepath.Join(old, "config.yaml"), "# 手で足したコメント\nrepo: o/app\nproject-dir: " + project + "\nworktrees-dir: " + home + "/wt\n" +
		"worktree-prefix: app-\nmain-branch: main\nreports-dir: " + old + "\nrequests-dir: " + old + "/inbox\nloop-name: 一回目\n" +
		"check-command: make check   # 検査\nprepare-command: >-\n  npm ci\nrounds: 7\nuser-persona: 家族\nharness:\n  runner:\n    command: claude -p\n"
}

func begin(t *testing.T, reports string) {
	t.Helper()
	store := recordfile.NewRecordFile(settings.Record(filepath.Join(reports, "harness")), func() record.Instant { return 1 }, nil)
	if _, err := store.Append(record.NewLoopStartedEntry(1, "go-1", "d", 1)); err != nil {
		t.Fatal(err)
	}
}

func TestInheritingKeepsCommentsAndOtherKeysAndSwapsTheFolder(t *testing.T) {
	f, home, project := newFolder(t)
	config, body := previousConfig(home, project)
	write(t, config, body)
	begin(t, filepath.Dir(config))
	prev, found, err := f.Previous(config)
	if err != nil || !found || !prev.Started || prev.Running || prev.Repo != "o/app" || prev.Check != "make check" || prev.Prepare != "npm ci" {
		t.Fatalf("%+v %v %v", prev, found, err)
	}
	p := newPlan(t, f, project)
	p.Previous = &prev
	p.Prepare, p.Check, p.Build = domain.NewCommand("", ""), domain.NewCommand("make check", ""), domain.NewCommand("make build", "")
	create(t, f, p)
	got := read(t, p.Config)
	for _, want := range []string{"# 手で足したコメント", "# 検査", "reports-dir: " + p.Reports, "user-persona: 家族", "rounds: 7", "build-command: make build"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q が無い:\n%s", want, got)
		}
	}
	s, err := settings.Read(p.Config)
	if err != nil {
		t.Fatal(err)
	}
	// WHY: 引き継ぎで欄を足すと、前のループが頼んでいない形式検証が黙って始まる
	if s.FormalCheck || strings.Contains(got, "formal-check") {
		t.Fatalf("前の設定に無い欄を足した:\n%s", got)
	}
	if s.PrepareCommand != "" || s.BuildCommand != "make build" || s.Requests != filepath.Join(p.Reports, "requests") || strings.Contains(got, "一回目") {
		t.Fatalf("%+v\n%s", s, got)
	}
	if read(t, config) != body {
		t.Fatal("始めたループの設定を書き換えた")
	}
}

func TestRulesRemovedAfterTheFirstInitArePlacedAgain(t *testing.T) {
	f, home, project := newFolder(t)
	first := newPlan(t, f, project)
	create(t, f, first)
	comments := filepath.Join(home, "agent-reports", "app-rules", "comment-policy.md")
	screens := filepath.Join(home, "agent-reports", "app-rules", "ui-design-principles.md")
	original := read(t, comments)
	if err := os.Remove(comments); err != nil {
		t.Fatal(err)
	}
	write(t, screens, "直した原則")
	prev, _, err := f.Previous(first.Config)
	if err != nil {
		t.Fatal(err)
	}
	prev.Started = true
	next := newPlan(t, f, project)
	next.Previous = &prev
	create(t, f, next)
	if next.Config == first.Config || read(t, comments) != original || read(t, screens) != "直した原則" {
		t.Fatalf("消した決まりを置き直さないか、直した決まりを書き換えた: %q %q", read(t, comments), read(t, screens))
	}
}

func TestAnUnstartedPreviousLoopKeepsItsFolder(t *testing.T) {
	f, home, project := newFolder(t)
	config, body := previousConfig(home, project)
	write(t, config, body)
	p := unstarted(t, f, config)
	create(t, f, p)
	got := read(t, config)
	for _, want := range []string{"reports-dir: " + p.Reports, "requests-dir: " + p.Reports + "/inbox", "loop-name: 一回目", "check-command: make ci # 検査"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q が無い:\n%s", want, got)
		}
	}
}

func unstarted(t *testing.T, f application.LoopFolder, config string) application.Plan {
	t.Helper()
	prev, _, err := f.Previous(config)
	if err != nil || prev.Started {
		t.Fatalf("%+v %v", prev, err)
	}
	return application.Plan{Previous: &prev, Project: prev.Project, Config: config, Reports: prev.Reports, Check: domain.NewCommand("make ci", ""), Language: prev.Language}
}

func TestANewConfigIsWrittenInTheChosenLanguage(t *testing.T) {
	for l, header := range map[message.Language]string{message.Japanese: "# 改善ループの設定", message.English: "# Settings of the improvement loop"} {
		f, _, project := newFolder(t)
		p := newPlan(t, f, project)
		p.Language = l
		create(t, f, p)
		if got := read(t, p.Config); !strings.HasPrefix(got, header) || !strings.Contains(got, "\nlanguage: "+string(l)+"\n") {
			t.Errorf("%s:\n%s", l, got)
		}
	}
}

func TestTheLanguageOfThePreviousLoopChangesOnlyWhenAskedTo(t *testing.T) {
	for _, c := range []struct {
		written string
		asked   message.Language
		want    string
	}{{"", message.Japanese, ""}, {"", message.English, "language: en\n"}, {"language: en # 言語\n", message.Japanese, "language: ja # 言語\n"}} {
		f, home, project := newFolder(t)
		config, body := previousConfig(home, project)
		write(t, config, body+c.written)
		p := unstarted(t, f, config)
		p.Language = c.asked
		create(t, f, p)
		got := read(t, config)
		if _, line, found := strings.Cut(got, "language: "); found != (c.want != "") || (found && "language: "+line != c.want) || !strings.Contains(got, "# 手で足したコメント") {
			t.Errorf("%q を %s に:\n%s", c.written, c.asked, got)
		}
	}
}

func TestAFolderTakenWhileWaitingIsNotOverwritten(t *testing.T) {
	f, _, project := newFolder(t)
	first, second := newPlan(t, f, project), newPlan(t, f, t.TempDir())
	create(t, f, first)
	before := read(t, first.Config)
	draft, err := f.Draft(second)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Write(draft); !errors.Is(err, errTaken) || read(t, first.Config) != before {
		t.Fatalf("先に作られたループを上書きした %v", err)
	}
}

func TestALoopStartedWhileWaitingKeepsItsConfig(t *testing.T) {
	f, home, project := newFolder(t)
	config, body := previousConfig(home, project)
	write(t, config, body)
	p := unstarted(t, f, config)
	draft, err := f.Draft(p)
	if err != nil {
		t.Fatal(err)
	}
	begin(t, p.Reports)
	if err := f.Write(draft); !errors.Is(err, errChanged) || read(t, config) != body {
		t.Fatalf("始まったループの設定を書き換えた %v", err)
	}
}

func TestAConfigChangedWhileWaitingIsNotOverwritten(t *testing.T) {
	for from, to := range map[string]string{"make check": "make all", "user-persona: 家族": "user-persona: 友人"} {
		f, home, project := newFolder(t)
		config, body := previousConfig(home, project)
		write(t, config, body)
		draft, err := f.Draft(unstarted(t, f, config))
		if err != nil {
			t.Fatal(err)
		}
		changed := strings.Replace(body, from, to, 1)
		write(t, config, changed)
		if err := f.Write(draft); !errors.Is(err, errChanged) || read(t, config) != changed {
			t.Errorf("見せた後に %q へ直された設定を上書きした %v", to, err)
		}
	}
}

func TestTheNextLoopIsWrittenAsShownEvenIfThePreviousConfigChangesMeanwhile(t *testing.T) {
	f, home, project := newFolder(t)
	config, body := previousConfig(home, project)
	write(t, config, body)
	begin(t, filepath.Dir(config))
	prev, _, err := f.Previous(config)
	if err != nil {
		t.Fatal(err)
	}
	p := newPlan(t, f, project)
	p.Previous, p.Check, p.Language = &prev, domain.NewCommand("make check", ""), prev.Language
	write(t, config, strings.Replace(body, "make check", "make all", 1)+"language: en\n")
	create(t, f, p)
	if s, err := settings.Read(p.Config); err != nil || s.CheckCommand != "make check" || s.Language != message.Japanese {
		t.Fatalf("見せた内容と違う設定を書いた %q %q %v", s.CheckCommand, s.Language, err)
	}
}

func TestRewritingLeavesTheFilesBesideTheConfigAlone(t *testing.T) {
	f, home, project := newFolder(t)
	config, body := previousConfig(home, project)
	write(t, config, body)
	write(t, config+".tmp", "人が置いた物")
	create(t, f, unstarted(t, f, config))
	left, err := filepath.Glob(filepath.Join(filepath.Dir(config), "*config*"))
	if err != nil || len(left) != 2 || read(t, config+".tmp") != "人が置いた物" {
		t.Fatalf("隣のファイルを書き換えたか、一時のファイルを残した %v %v", left, err)
	}
}

func TestRewritingReplacesTheFileBehindTheLinkInOneStep(t *testing.T) {
	f, home, project := newFolder(t)
	config, body := previousConfig(home, project)
	original := filepath.Join(home, "dotfiles", "app.yaml")
	write(t, original, body)
	if err := errors.Join(os.MkdirAll(filepath.Dir(config), 0o700), os.Symlink(original, config)); err != nil {
		t.Fatal(err)
	}
	opened, err := os.Open(original)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = opened.Close() }() // WHY: 読むだけなので、閉じられなくても結果は変わらない
	create(t, f, unstarted(t, f, config))
	if old, err := io.ReadAll(opened); err != nil || string(old) != body {
		t.Fatalf("元のファイルを直に書き換えた（途中で止まると値が残らない） %v\n%s", err, old)
	}
	if info, err := os.Lstat(config); err != nil || info.Mode()&os.ModeSymlink == 0 || !strings.Contains(read(t, original), "check-command: make ci") {
		t.Fatalf("リンクの先を書き直していない %v\n%s", err, read(t, original))
	}
}

func TestInheritingInAnotherCheckoutPointsAtThatCheckout(t *testing.T) {
	for _, spelled := range []string{"/old/app", "/old/app/", "/old/./app"} {
		f, home, _ := newFolder(t)
		config, body := previousConfig(home, spelled)
		write(t, config, body+"agents-file: AGENTS.md\ncomment-policy-file: /old/app/.claude/comment-policy.md\nui-principles-file: /old/app-other/x.md\n")
		prev, _, err := f.Previous(config)
		if err != nil {
			t.Fatal(err)
		}
		p := newPlan(t, f, "/moved/app")
		p.Previous = &prev
		create(t, f, p)
		got := read(t, p.Config)
		for _, want := range []string{"project-dir: /moved/app\n", "comment-policy-file: /moved/app/.claude/comment-policy.md\n",
			"ui-principles-file: /old/app-other/x.md\n", "agents-file: AGENTS.md\n"} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: %q が無い:\n%s", spelled, want, got)
			}
		}
	}
}

func TestAnInheritedValueThatIsNotTextIsRefusedAsTheRunnerDoes(t *testing.T) {
	f, home, project := newFolder(t)
	config, body := previousConfig(home, project)
	write(t, config, body+"ui-paths-regex: false\n")
	if _, err := f.Draft(unstarted(t, f, config)); !errors.Is(err, errRefusedByGuards) {
		t.Fatalf("断らない %v", err)
	}
}

func TestRewritingTouchesOnlyTheChangedValues(t *testing.T) {
	text, values, err := readValues(filepath.Join("..", "..", "..", "..", "skills", "improvement-loop", "references", "config.example.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if same, err := rewritten(text, values, nil); err != nil || same != text {
		t.Fatalf("替えないのに文が変わった %v", err)
	}
	changes := [][2]string{{"reports-dir", "/new"}, {"check-command", `npm run "a: b" # c`}, {"足した", "値"}}
	got, err := rewritten(text, values, changes)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range changes {
		values[c[0]] = c[1]
	}
	for _, want := range []string{"reports-dir: /new # <reports-dir>", "# <check-command>"} {
		if !strings.Contains(got, want) {
			t.Errorf("替えた行のコメント %q が消えた", want)
		}
	}
	after := map[string]any{}
	if err := yaml.Unmarshal([]byte(got), &after); err != nil || !reflect.DeepEqual(after, values) {
		t.Fatalf("替えていない値まで変わった %v\n%s", err, got)
	}
}

func TestAMissingPreviousConfigIsNotAnError(t *testing.T) {
	f, home, _ := newFolder(t)
	if _, found, err := f.Previous(filepath.Join(home, "none.yaml")); found || err != nil {
		t.Fatalf("%v %v", found, err)
	}
}
