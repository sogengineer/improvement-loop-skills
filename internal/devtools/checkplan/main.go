//declscope:core

package checkplan

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/devtools/checkplan/infrastructure/clock"
)

const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2
	usageText = "使い方: loopctl dev checkplan <plan|run|verify|heavy|times|inputs|lint|quarantine> [引数]"
)

type handler func(t *tool, tb table, args []string) int

func handlers() map[string]handler {
	return map[string]handler{
		"plan": planCommand(false), "run": planCommand(true), "verify": verifyCommand, "heavy": heavyCommand,
		"times": timesCommand, "inputs": inputsCommand, "lint": lintCommand, "quarantine": quarantineCommand,
	}
}

func Main(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		say(stderr, usageText)
		return exitUsage
	}
	run, ok := handlers()[args[0]]
	if !ok {
		say(stderr, fmt.Sprintf("loopctl dev checkplan: 知らないサブコマンド %q\n%s", args[0], usageText))
		return exitUsage
	}
	var rootArgs, rest []string
	for i := 1; i < len(args); i++ {
		if args[i] != "--root" && args[i] != "-root" {
			rest = append(rest, args[i])
			continue
		}
		rootArgs = append(rootArgs, args[i:min(i+2, len(args))]...)
		i++
	}
	flags := newFlags("checkplan", stderr)
	root := flags.String("root", ".", "リポジトリの根")
	if flags.Parse(rootArgs) != nil {
		return exitUsage
	}
	abs, err := filepath.Abs(*root)
	if err != nil {
		say(stderr, err.Error())
		return exitError
	}
	tb, err := loadTable(filepath.Join(abs, tableRel))
	if err != nil {
		say(stderr, fmt.Sprintf("検査の表を読めない: %s", err))
		return exitError
	}
	t := &tool{root: abs, wt: NewGit(abs), dir: storeDir(abs), now: clock.Now, toolchain: hostToolchain(), sources: goSources(abs),
		out: stdout, errs: stderr}
	keptOut, keptErrs := t.seen.tee(stdout, stderr)
	t.runCommand = commandRunner(abs, keptOut, keptErrs)
	t.start = t.now()
	return run(t, tb, rest)
}

func newFlags(name string, stderr io.Writer) *flag.FlagSet {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	return flags
}

func planCommand(run bool) handler {
	return func(t *tool, tb table, args []string) int {
		flags := newFlags("plan", t.errs)
		base := flags.String("base", tb.baseDefault, "差分の基点（merge-base を取る相手）")
		all := flags.Bool("all", false, "判定せずすべて回す")
		occasion := flags.String("stage", occasionPR, "check は変異（PR の前だけの検査）を外す。既定は pr")
		noSkip := flags.Bool("no-skip", false, "前に通った結果を使わずに全部流す（通れば控えは書く）")
		if flags.Parse(args) != nil {
			return exitUsage
		}
		if *occasion != occasionCheck && *occasion != occasionPR {
			say(t.errs, fmt.Sprintf("--stage は check か pr: %s", *occasion))
			return exitUsage
		}
		current, hasCurrent := chromeVersion()
		recorded, hasRecorded := recordedChrome()
		p, err := buildPlan(t.wt, tb, *base, *all, chromeReason(current, hasCurrent, recorded, hasRecorded), *occasion)
		if err != nil {
			say(t.errs, err.Error())
			return exitError
		}
		say(t.out, formatPlan(p, tb))
		if !run {
			return exitOK
		}
		return t.run(p, tb, current, *noSkip)
	}
}

func verifyCommand(t *tool, tb table, args []string) int {
	flags := newFlags("verify", t.errs)
	base := flags.String("base", tb.baseDefault, "差分の基点（merge-base を取る相手）")
	if flags.Parse(args) != nil {
		return exitUsage
	}
	return verifyImpact(t.wt, tb, *base, t.out)
}

func heavyCommand(t *tool, tb table, _ []string) int {
	_, _ = fmt.Fprint(t.out, formatHeavy(tb)) // WHY: 出力先に書けないときは知らせる先が無い
	return exitOK
}

func (t *tool) readRuns(override string) (lines []string, shown string, err error) {
	path := override
	if path == "" && t.dir == "" {
		return nil, "git の共通のフォルダを決められない", fs.ErrNotExist
	}
	if path == "" {
		path = filepath.Join(t.dir, "runs.jsonl")
	}
	if info, statErr := os.Stat(path); statErr != nil || !info.Mode().IsRegular() {
		return nil, path, fs.ErrNotExist
	}
	lines, err = readLines(path)
	return lines, path, err
}

func timesCommand(t *tool, tb table, args []string) int {
	flags := newFlags("times", t.errs)
	path := flags.String("runs", "", "runs.jsonl の場所（既定は git の共通のフォルダの下）")
	if flags.Parse(args) != nil {
		return exitUsage
	}
	lines, shown, err := t.readRuns(*path)
	if err != nil {
		say(t.out, fmt.Sprintf("回した記録が無い（%s）", shown))
		return exitOK
	}
	runs, broken := parseRuns(lines)
	_, _ = fmt.Fprint(t.out, formatTimes(runs, tb, broken)) // WHY: 出力先に書けないときは知らせる先が無い
	return exitOK
}

func inputsCommand(t *tool, _ table, args []string) int {
	flags := newFlags("inputs", t.errs)
	files := flags.Bool("files", false, "入力のファイルも並べる")
	if flags.Parse(args) != nil {
		return exitUsage
	}
	listed, err := t.wt.Files()
	if err != nil {
		say(t.errs, err.Error())
		return exitError
	}
	for _, check := range []string{"T1", "M1"} {
		units, why := t.units(check, listed)
		suffix := ""
		if len(why) > 0 {
			suffix = " 決められない: " + strings.Join(why, "；")
		}
		say(t.out, fmt.Sprintf("## %s（単位 %d）%s", check, len(units), suffix))
		for _, u := range units {
			say(t.out, fmt.Sprintf("- %s: 入力 %d ファイル・分からない所 %d", u.label, len(u.in.files), len(u.in.unknown)))
			for _, item := range u.in.unknown {
				say(t.out, "  - 分からない: "+item)
			}
			if *files {
				for _, f := range sortedKeys(u.in.files) {
					say(t.out, "  - "+f)
				}
			}
		}
	}
	return exitOK
}

func lintCommand(t *tool, tb table, _ []string) int {
	listed, err := t.wt.Files()
	if err != nil {
		say(t.errs, err.Error())
		return exitError
	}
	problems := t.lintInputs(tb, listed)
	if len(problems) == 0 {
		say(t.out, "入力と引き金の表は合っている")
		return exitOK
	}
	say(t.out, strings.Join(problems, "\n"))
	return exitError
}

func quarantineCommand(t *tool, _ table, args []string) int {
	if len(args) == 0 {
		say(t.errs, "使い方: loopctl dev checkplan quarantine <verify|detect|add> [引数]")
		return exitUsage
	}
	flags := newFlags("quarantine", t.errs)
	today := flags.String("today", "", "今日の日付（YYYY-MM-DD。既定は今日）")
	runsPath := flags.String("runs", "", "runs.jsonl の場所（detect。既定は git の共通のフォルダの下）")
	add := quarantineEntry{}
	flags.StringVar(&add.Check, "check", "", "add: 落ちて通った検査の記号")
	flags.StringVar(&add.Test, "test", "", "add: テストの名")
	flags.StringVar(&add.Request, "request", "", "add: 直す要求の見出し")
	record := flags.String("record", filepath.Join(t.root, "tools", "flaky-quarantine.json"), "隔離の記録の場所")
	if flags.Parse(args[1:]) != nil {
		return exitUsage
	}
	if *today == "" {
		*today = t.now().Format(dayLayout)
	}
	if _, ok := dayOf(*today); !ok {
		say(t.out, fmt.Sprintf("--today が読めない: %s", *today))
		return exitUsage
	}
	if args[0] == "detect" {
		lines, _, err := t.readRuns(*runsPath)
		runs, _ := parseRuns(lines)
		if err != nil {
			runs = nil
		}
		say(t.out, sameTreeFailures(runs))
		return exitOK
	}
	if args[0] != "verify" && args[0] != "add" {
		say(t.errs, "quarantine には verify・detect・add のどれかを書く")
		return exitUsage
	}
	if args[0] == "add" && (add.Check == "" || add.Test == "" || add.Request == "") {
		say(t.out, "add には --check・--test・--request が要る")
		return exitUsage
	}
	raw, err := os.ReadFile(*record)
	if err != nil {
		say(t.errs, err.Error())
		return exitError
	}
	if args[0] == "verify" {
		return verifyQuarantine(t.out, raw, *today)
	}
	add.Since = *today
	out, note, ok := quarantineAdd(raw, add, *today)
	say(t.out, note)
	if ok && out != nil {
		if err := saveQuarantine(*record, out); err != nil {
			say(t.errs, err.Error())
			ok = false
		}
	}
	if !ok {
		return exitError
	}
	return exitOK
}

func verifyQuarantine(out io.Writer, raw []byte, today string) int {
	if found := quarantineProblems(raw, today); len(found) > 0 {
		say(out, strings.Join(found, "\n"))
		return exitError
	}
	var book quarantineBook
	if json.Unmarshal(raw, &book) != nil {
		book.Entries = nil
	}
	say(out, fmt.Sprintf("隔離は %d 件で、上限の内", len(book.Entries)))
	return exitOK
}
