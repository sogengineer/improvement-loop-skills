//declscope:core

package distributioncli

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/distribution/application"
	"github.com/sogengineer/improvement-loop-skills/internal/distribution/domain"
)

const initUsage = "使い方: loopctl init [--yes] [--check <コマンド>] [--build <コマンド>] [--prepare <コマンド>] [--from <前の config.yaml>]"

var errNoAnswer = errors.New("返事を読めない。確かめずに作るときは --yes を付ける")

var errNoCheck = errors.New("検査のコマンドが見つからない。--check '<コマンド>' を付ける")

type dialog struct {
	in   *bufio.Reader
	out  io.Writer
	home string
}

func (d dialog) ask(question string) (string, bool) {
	_, _ = fmt.Fprint(d.out, question) // WHY: 書けないときは、返事を読めずに終わる
	line, err := d.in.ReadString('\n')
	return strings.TrimSpace(line), err == nil || line != ""
}

func Init(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("init", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	yes := flags.Bool("yes", false, "")
	from := flags.String("from", "", "")
	given := map[string]*string{"prepare": flags.String("prepare", "", ""), "check": flags.String("check", "", ""), "build": flags.String("build", "", "")}
	if flags.Parse(args) != nil || flags.NArg() > 0 {
		say(stderr, initUsage)
		return exitUsage
	}
	here, err := newPlace()
	if err != nil {
		return fail(stderr, err)
	}
	if *from != "" {
		if *from, err = filepath.Abs(*from); err != nil {
			return fail(stderr, err)
		}
	}
	in := application.NewInitializer(here.repo(), here.folder(), here.finisher(stdin, stdout, stderr))
	plan, err := in.Survey(*from)
	if err != nil {
		return fail(stderr, err)
	}
	flags.Visit(func(f *flag.Flag) {
		if value, ok := given[f.Name]; ok {
			setCommand(&plan, f.Name, strings.TrimSpace(*value))
		}
	})
	d := dialog{in: bufio.NewReader(stdin), out: stdout, home: here.home}
	if err := d.confirm(&plan, *yes); err != nil {
		say(stderr, err.Error())
		return exitUsage
	}
	unregistered, err := in.Create(plan)
	if err != nil {
		return fail(stderr, err)
	}
	if unregistered != nil {
		say(stderr, "Loop Board の一覧に足せなかった。Loop Board から足す: "+unregistered.Error())
	}
	command := "loopctl"
	// WHY: npx は流している間だけ自分の loopctl を PATH に載せるので、見つかっても後では打てない
	if found, err := exec.LookPath(command); err != nil || strings.Contains(found, "/node_modules/.bin/") {
		command = "npx improvement-loop"
	}
	say(stdout, fmt.Sprintf("できた: %s\n\n困りごとを置く（任意）: %s request \"読み取りに失敗したとき、理由が分からない\"\n回す: %s runner",
		d.short(plan.Config), command, command))
	return exitOK
}

func setCommand(p *application.Plan, name, line string) {
	to := map[string]*domain.Command{"prepare": &p.Prepare, "check": &p.Check, "build": &p.Build}[name]
	if line != to.Line() {
		*to = domain.NewCommand(line, "")
	}
}

func (d dialog) confirm(p *application.Plan, yes bool) error {
	if p.Missing != "" {
		say(d.out, "前の設定 "+p.Missing+" が無いので、新しく作る")
	}
	for p.Check.Line() == "" && !p.Table {
		if yes {
			return errNoCheck
		}
		line, ok := d.ask("検査のコマンドが見つからない。検査のコマンド: ")
		if !ok {
			return errNoCheck
		}
		setCommand(p, "check", line)
	}
	for {
		d.show(*p)
		if yes {
			return nil
		}
		answer, ok := d.ask("\nこの内容で作りますか？ [Y/n] ")
		for ok && !isYes(answer) && !isNo(answer) {
			answer, ok = d.ask("この内容で作りますか？ [Y/n] ")
		}
		switch {
		case !ok:
			return errNoAnswer
		case isYes(answer):
			return nil
		}
		if err := d.revise(p); err != nil {
			return err
		}
	}
}

func isYes(answer string) bool {
	return answer == "" || strings.EqualFold(answer, "y") || strings.EqualFold(answer, "yes")
}

func isNo(answer string) bool {
	return strings.EqualFold(answer, "n") || strings.EqualFold(answer, "no")
}

func (d dialog) revise(p *application.Plan) error {
	for _, c := range []struct{ name, label, now string }{
		{"prepare", "準備", p.Prepare.Line()}, {"check", "検査", p.Check.Line()}, {"build", "ビルド", p.Build.Line()}} {
		question := fmt.Sprintf("%sのコマンド [%s]: ", c.label, c.now)
		line, ok := d.ask(question)
		for ok && line == "-" && c.name == "check" {
			say(d.out, "検査は無しにできない。コマンドを入れるか、Enter でそのままにする")
			line, ok = d.ask(question)
		}
		switch {
		case !ok:
			return errNoAnswer
		case line == "-":
			setCommand(p, c.name, "")
		case line != "":
			setCommand(p, c.name, line)
		}
	}
	return nil
}

func (d dialog) short(path string) string {
	if rest, found := strings.CutPrefix(path, d.home+"/"); found {
		return "~/" + rest
	}
	return path
}

func (d dialog) show(p application.Plan) {
	var lines []string
	add := func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	if p.Previous != nil {
		add("前の設定を引き継ぐ: %s", d.short(p.Previous.Config))
	}
	add("対象: %s（%s）  %s", p.Repo, p.MainBranch, d.short(p.Project))
	command := func(label string, c domain.Command) {
		switch {
		case c.Line() == "":
		case c.From() == "":
			add("%s: %s", label, c.Line())
		default:
			add("%s: %s（%s から）", label, c.Line(), c.From())
		}
	}
	command("準備", p.Prepare)
	command("検査", p.Check)
	if p.Check.Line() == "" {
		add("検査: tools/check-plan.json の表から選ぶ")
	}
	command("ビルド", p.Build)
	if p.Review != "" {
		add("独立レビュー: %s", p.Review)
	}
	if strings.Contains(p.Agent, "--permission-mode auto") {
		add("エージェント: %s（編集とコマンドは、Claude Code の自動の確認を通る）", p.Agent)
	} else {
		add("エージェント: %s", p.Agent)
	}
	if p.Themes > 0 {
		add("回す量: %d周（1周に%d件まで）", p.Rounds, p.Themes)
	} else {
		add("回す量: %d周", p.Rounds)
	}
	add("場所: %s", d.short(p.Reports))
	if p.Finishing {
		parts := "Claude Code のスキルとフック"
		if runtime.GOOS == "darwin" {
			parts += "・Loop Board（~/Applications）"
		}
		add("入れる物: %s", parts)
	}
	if len(p.Warnings) > 0 {
		add("")
		lines = append(lines, p.Warnings...)
	}
	say(d.out, strings.Join(lines, "\n"))
}
