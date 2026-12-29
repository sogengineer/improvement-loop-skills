//declscope:core

package distributioncli

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	record "github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
)

var japanese = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}、。（）・]`)

func onlyEnglish(t *testing.T, said string, wants ...string) {
	t.Helper()
	contains(t, said, wants...)
	if left := strings.ReplaceAll(said, "(--lang ja for 日本語)", ""); japanese.MatchString(left) {
		t.Errorf("日本語が混じる %q:\n%s", japanese.FindAllString(left, -1), said)
	}
}

func TestEverythingIsSaidInEnglishOnceItIsAskedFor(t *testing.T) {
	w := newMachine(t)
	w.setup(`[ "$*" = "--lang=en --check" ] && exit 3; [ "$*" = --lang=en ] && echo finished`)
	code, out, errOut := w.run("x\nn\n-\n-\nmake all\n-\n\n", "init", "--lang", "en")
	if code != 0 {
		t.Fatalf("%d %s %s", code, out, errOut)
	}
	onlyEnglish(t, out+errOut, "Target: you/my-app (main)  "+w.project, "Prepare: npm ci (from package-lock.json)", "Check: npm run check (from package.json)",
		"Build: npm run build (from package.json)", "Independent review: codex exec --sandbox read-only", "Rounds: 3 (max PRs per round: 2)",
		"Folder: ~/agent-reports/my-app-1", "Installs: Claude Code skills and hooks", "Language: English", "Create it with these settings? [Y/n]",
		"Prepare command [npm ci]: ", "The check cannot be left out.", "finished", "Done: ~/agent-reports/my-app-1/config.yaml", "Run the loop: npx improvement-loop runner")
	contains(t, get(t, w.config(1)), "# Settings of the improvement loop", "\nlanguage: en\n")

	_, out, errOut = w.run("", "request", "It fails")
	onlyEnglish(t, out+errOut, "Filed in the request inbox: It fails", "Start the loop with loopctl runner")
	if _, _, said := w.complete("runner"); !strings.HasPrefix(said, "The loop has started.") || japanese.MatchString(said) {
		t.Errorf("始めた知らせ %q", said)
	}
	put(t, filepath.Join(w.home, "agent-reports", "my-app-2", "x"), "", 0o600)
	_, out, errOut = w.run("", "init", "--yes")
	onlyEnglish(t, out+errOut, "Carries over the settings in: ~/agent-reports/my-app-1/config.yaml", "The previous loop has not finished.")
	contains(t, get(t, w.config(3)), "\nlanguage: en\n")
}

func TestTheNextLoopCanBeSwitchedBackToJapanese(t *testing.T) {
	w := newMachine(t)
	w.run("", "init", "--yes", "--lang", "en")
	_, out, _ := w.run("", "init", "--yes", "--lang", "ja")
	contains(t, out, "前の設定を引き継ぐ", "言語: 日本語（English は --lang en）", "できた: ~/agent-reports/my-app-1/config.yaml")
	contains(t, get(t, w.config(1)), "\nlanguage: ja\n")
}

func TestAnUnknownLanguageShowsTheUsageAndCreatesNothing(t *testing.T) {
	w := newMachine(t)
	code, _, errOut := w.run("", "init", "--yes", "--lang", "fr")
	contains(t, errOut, "使い方: loopctl init", "--lang ja|en")
	if code != 2 {
		t.Fatal(code)
	}
	w.nothingMade()
}

func TestRefusalsAreSaidInTheLanguageOfTheMachine(t *testing.T) {
	for want, c := range map[string]struct {
		arrange func(machine)
		args    string
		code    int
	}{
		"Usage: loopctl <subcommand>":                        {nil, "", 2},
		"loopctl: unknown subcommand \"nosuch\"":             {nil, "nosuch", 2},
		"Usage: loopctl init":                                {nil, "init --typo", 2},
		"Usage: loopctl request":                             {nil, "request", 2},
		"Usage: loopctl setup":                               {nil, "setup x", 2},
		"Cannot tell which loop you mean.":                   {nil, "status", 2},
		"This loopctl was built from source.":                {nil, "setup", 1},
		"Cannot read your answer.":                           {nil, "init", 2},
		"You have no write access to you/my-app. Get access": {func(w machine) { w.gh("READ") }, "init --yes", 1},
		"Cannot read the GitHub repository.":                 {func(w machine) { w.tool("gh", "exit 1") }, "init --yes", 1},
		"origin is not a GitHub repository.":                 {func(w machine) { w.git("remote", "remove", "origin") }, "init --yes", 1},
		"No check command was found.":                        {func(w machine) { put(w.t, filepath.Join(w.project, "package.json"), `{}`, 0o600) }, "init --yes", 2},
		"Setup failed.":                                      {func(w machine) { w.setup(`[ "$2" = --check ] && exit 3; exit 1`) }, "init --yes", 1},
		"Cannot tell whether setup is needed.":               {func(w machine) { w.setup("exit 9") }, "init --yes", 1},
		"The previous settings /gone.yaml do not exist":      {func(w machine) { w.git("config", "--local", "improvement-loop.config", "/gone.yaml") }, "init --yes", 0},
		"The settings /gone.yaml do not exist.":              {func(w machine) { w.git("config", "--local", "improvement-loop.config", "/gone.yaml") }, "status", 2},
		"The main checkout is on side.":                      {func(w machine) { w.git("checkout", "-q", "-b", "side") }, "init --yes", 0},
	} {
		w := newMachine(t)
		w.vars = []string{"LC_ALL=en_US.UTF-8"}
		if c.arrange != nil {
			c.arrange(w)
		}
		code, out, errOut := w.run("", strings.Fields(c.args)...)
		if code != c.code {
			t.Errorf("loopctl %s: %d（期待 %d）", c.args, code, c.code)
		}
		onlyEnglish(t, out+errOut, want)
	}
}

func TestRefusingANextLoopIsSaidInTheLanguageOfThePreviousOne(t *testing.T) {
	w := newMachine(t)
	w.run("", "init", "--yes", "--lang", "en")
	w.gh("READ")
	code, out, errOut := w.run("", "init", "--yes")
	onlyEnglish(t, out+errOut, "You have no write access to you/my-app.")
	if code != 1 {
		t.Fatal(code)
	}
	w.gh("WRITE")
	w.setup("exit 9")
	code, out, errOut = w.run("", "init", "--yes")
	onlyEnglish(t, out+errOut, "Cannot tell whether setup is needed.")
	if code != 1 {
		t.Fatal(code)
	}
	lock := oslock.RunnerLock(filepath.Join(filepath.Dir(w.config(1)), "harness"))
	put(t, lock, "", 0o600)
	held, err := oslock.Hold(lock)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Close() }() // WHY: 試験の終わりに外せなくても、プロセスの終わりで外れる
	code, out, errOut = w.run("", "init", "--yes")
	onlyEnglish(t, out+errOut, "The runner of the previous loop is still running. Stop it with loopctl runner instruct --config "+w.config(1)+" halt")
	if code != 1 {
		t.Fatal(code)
	}
	_, _, errOut = w.run("", "init", "--yes", "--lang", "ja")
	contains(t, errOut, "前のループのランナーが動いている")
}

func finishLoop(t *testing.T, config string) {
	t.Helper()
	store := recordfile.NewRecordFile(settings.Record(filepath.Join(filepath.Dir(config), "harness")), func() record.Instant { return 1 }, nil)
	if _, err := store.Append(record.NewEscalatedEntry(record.NewStamp(1, 0, "", 0), record.RunTimeLimit, "", 0).WithNote(engine.FollowEndNote)); err != nil {
		t.Fatal(err)
	}
}

func TestAStartedLoopKeepsTheLanguageItStartedWith(t *testing.T) {
	w := newMachine(t)
	w.run("", "init", "--yes")
	w.run("", "start")
	put(t, w.config(1), strings.Replace(get(t, w.config(1)), "\nlanguage: ja\n", "\nlanguage: en\n", 1), 0o600)
	code, out, errOut := w.run("", "request", "読めない")
	contains(t, out, "受け箱に置いた: 読めない")
	if code != 0 {
		t.Fatalf("%d %s", code, errOut)
	}
	finishLoop(t, w.config(1))
	t.Setenv("HOME", w.home)
	_, _, said := w.complete("runner")
	contains(t, said, "このループは終わっている")
}
