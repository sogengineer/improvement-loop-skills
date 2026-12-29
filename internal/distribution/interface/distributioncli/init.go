//declscope:core

package distributioncli

import (
	"bufio"
	"flag"
	"io"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/distribution/application"
	"github.com/sogengineer/improvement-loop-skills/internal/distribution/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/infrastructure/locale"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/interface/terminal"
)

var errNoAnswer = message.Errorf("返事を読めない。確かめずに作るときは --yes を付ける",
	"Cannot read your answer. To create the loop without being asked, add --yes.")

var errNoCheck = message.Errorf("検査のコマンドが見つからない。--check '<コマンド>' を付ける",
	"No check command was found. Add --check '<command>'.")

func initUsage() message.Text {
	return message.New("使い方: loopctl init [--yes] [--lang ja|en] [--check <コマンド>] [--build <コマンド>] [--prepare <コマンド>] [--from <前の config.yaml>]",
		"Usage: loopctl init [--yes] [--lang ja|en] [--check <command>] [--build <command>] [--prepare <command>] [--from <previous config.yaml>]")
}

type dialog struct {
	in   *bufio.Reader
	term terminal.Terminal
	home string
}

func (d dialog) ask(question message.Text) (string, bool) {
	d.term.Ask(question)
	line, err := d.in.ReadString('\n')
	return strings.TrimSpace(line), err == nil || line != ""
}

func Init(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("init", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	yes, from, lang := flags.Bool("yes", false, ""), flags.String("from", "", ""), flags.String("lang", "", "")
	given := map[string]*string{"prepare": flags.String("prepare", "", ""), "check": flags.String("check", "", ""), "build": flags.String("build", "", "")}
	parsed := flags.Parse(args) == nil && flags.NArg() == 0
	machine := locale.Detect()
	term := terminal.New(stdout, stderr, machine)
	asked, known := message.NewLanguage(*lang)
	if known {
		term = term.In(asked)
	}
	if !parsed || (*lang != "" && !known) {
		term.Warn(initUsage())
		return exitUsage
	}
	here, err := newPlace()
	if err != nil {
		return fail(term, err)
	}
	if *from != "" {
		if *from, err = filepath.Abs(*from); err != nil {
			return fail(term, err)
		}
	}
	in := application.NewInitializer(here.repo(), here.folder(), here.finisher(stdin, stdout, stderr), machine)
	plan, err := in.Survey(*from, asked)
	if err != nil {
		return fail(term, err)
	}
	flags.Visit(func(f *flag.Flag) {
		if value, ok := given[f.Name]; ok {
			setCommand(&plan, f.Name, strings.TrimSpace(*value))
		}
	})
	term = term.In(plan.Language)
	d := dialog{in: bufio.NewReader(stdin), term: term, home: here.home}
	if err := d.confirm(&plan, *yes); err != nil {
		term.Fail(err)
		return exitUsage
	}
	unregistered, err := in.Create(plan)
	if err != nil {
		return fail(term, err)
	}
	if unregistered != nil {
		term.Warn(message.New("Loop Board の一覧に足せなかった。Loop Board から足す: %v",
			"Could not add the loop to the list in Loop Board. Add it from Loop Board: %v", unregistered))
	}
	command := "loopctl"
	// WHY: npx は流している間だけ自分の loopctl を PATH に載せるので、見つかっても後では打てない
	if found, err := exec.LookPath(command); err != nil || strings.Contains(found, "/node_modules/.bin/") {
		command = "npx improvement-loop"
	}
	term.Say(message.New("できた: %s\n\n困りごとを置く（任意）: %s request \"読み取りに失敗したとき、理由が分からない\"\n回す: %s runner",
		"Done: %s\n\nLeave a problem (optional): %s request \"When a read fails, I cannot tell why\"\nRun the loop: %s runner",
		d.short(plan.Config), command, command))
	return exitOK
}

func setCommand(p *application.Plan, name, line string) {
	to := map[string]*domain.Command{"prepare": &p.Prepare, "check": &p.Check, "build": &p.Build}[name]
	if line != to.Line() {
		*to = domain.NewCommand(line, "")
	}
}

func commandLabel(name string) message.Text {
	switch name {
	case "prepare":
		return message.New("準備", "Prepare")
	case "check":
		return message.New("検査", "Check")
	}
	return message.New("ビルド", "Build")
}

func (d dialog) confirm(p *application.Plan, yes bool) error {
	if p.Missing != "" {
		d.term.Say(message.New("前の設定 %s が無いので、新しく作る", "The previous settings %s do not exist, so new ones will be created.", p.Missing))
	}
	for p.Check.Line() == "" && !p.Table {
		if yes {
			return errNoCheck
		}
		line, ok := d.ask(message.New("検査のコマンドが見つからない。検査のコマンド: ", "No check command was found. Check command: "))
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
		question := message.New("この内容で作りますか？ [Y/n] ", "Create it with these settings? [Y/n] ")
		answer, ok := d.ask(message.New("\n%s", "\n%s", question))
		for ok && !isYes(answer) && !isNo(answer) {
			answer, ok = d.ask(question)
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
	for _, c := range []struct{ name, now string }{{"prepare", p.Prepare.Line()}, {"check", p.Check.Line()}, {"build", p.Build.Line()}} {
		question := message.New("%sのコマンド [%s]: ", "%s command [%s]: ", commandLabel(c.name), c.now)
		line, ok := d.ask(question)
		for ok && line == "-" && c.name == "check" {
			d.term.Say(message.New("検査は無しにできない。コマンドを入れるか、Enter でそのままにする",
				"The check cannot be left out. Enter a command, or press Enter to keep this one."))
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

func (d dialog) command(name string, c domain.Command) {
	switch {
	case c.Line() == "":
	case c.From() == "":
		d.term.Say(message.New("%s: %s", "%s: %s", commandLabel(name), c.Line()))
	default:
		d.term.Say(message.New("%s: %s（%s から）", "%s: %s (from %s)", commandLabel(name), c.Line(), c.From()))
	}
}

func (d dialog) show(p application.Plan) {
	if p.Previous != nil {
		d.term.Say(message.New("前の設定を引き継ぐ: %s", "Carries over the settings in: %s", d.short(p.Previous.Config)))
	}
	d.term.Say(message.New("対象: %s（%s）  %s", "Target: %s (%s)  %s", p.Repo, p.MainBranch, d.short(p.Project)))
	d.command("prepare", p.Prepare)
	d.command("check", p.Check)
	if p.Check.Line() == "" {
		d.term.Say(message.New("検査: tools/check-plan.json の表から選ぶ", "Check: chosen from the table in tools/check-plan.json"))
	}
	d.command("build", p.Build)
	if p.Review != "" {
		d.term.Say(message.New("独立レビュー: %s", "Independent review: %s", p.Review))
	}
	if strings.Contains(p.Agent, "--permission-mode auto") {
		d.term.Say(message.New("エージェント: %s（編集とコマンドは、Claude Code の自動の確認を通る）",
			"Agent: %s (edits and commands go through Claude Code's automatic review)", p.Agent))
	} else {
		d.term.Say(message.New("エージェント: %s", "Agent: %s", p.Agent))
	}
	if p.Themes > 0 {
		d.term.Say(message.New("回す量: %d周（1周に%d件まで）", "Rounds: %d (max PRs per round: %d)", p.Rounds, p.Themes))
	} else {
		d.term.Say(message.New("回す量: %d周", "Rounds: %d", p.Rounds))
	}
	d.term.Say(message.New("場所: %s", "Folder: %s", d.short(p.Reports)))
	if p.Finishing {
		parts := message.New("Claude Code のスキルとフック", "Claude Code skills and hooks")
		if runtime.GOOS == "darwin" {
			parts = message.New("%s・Loop Board（~/Applications）", "%s, Loop Board (~/Applications)", parts)
		}
		d.term.Say(message.New("入れる物: %s", "Installs: %s", parts))
	}
	// WHY: 替え方を替える先の言語でも書かないと、表示の言語を読めない人が替えられない
	d.term.Say(message.New("言語: %[1]s（%[2]s は --lang en）", "Language: %[2]s (--lang ja for %[1]s)", "日本語", "English"))
	for i, warning := range p.Warnings {
		if i == 0 {
			warning = message.New("\n%s", "\n%s", warning)
		}
		d.term.Say(warning)
	}
}
