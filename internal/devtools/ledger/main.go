//declscope:core

// WHY: 引数の形を変えると、検査の表に書いた呼び出しが落ちる
package ledger

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	exitOK    = 0
	exitFail  = 1
	exitUsage = 2
	usageText = "使い方: loopctl dev ledger <property verify|mutants run|findings verify> [引数]"
)

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

func Main(args []string, stdout, stderr io.Writer) int {
	return MainWith(args, stdout, stderr, RealExec)
}

func MainWith(args []string, stdout, stderr io.Writer, run Exec) int {
	if len(args) < 2 || args[1] != map[string]string{"property": "verify", "mutants": "run", "findings": "verify"}[args[0]] {
		say(stderr, usageText)
		return exitUsage
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", ".", "リポジトリの根")
	base := flags.String("base", "", "比べる元の ref（merge-base を取る相手）")
	noBase := flags.Bool("no-base-run", false, "base の版の実行を省く（base の版の実行自身が使う）")
	when := flags.String("stage", "pr", "check か pr。変異は pr だけで回す")
	only := flags.String("only", "", "この記号だけ回す")
	body := flags.String("body", "", "PR の本文のファイル")
	ids := flags.String("ids", "", "足したはずの項目の id をカンマで並べる")
	unloadable := flags.String("unloadable", "", "守りを載せられない場所をカンマで並べる")
	agent := flags.Bool("agent", false, "ループのエージェントの差分。人だけが変えるファイルを変えたら落とす")
	known := flags.String("known", "", "base のほかに、既知とみなす台帳の ref")
	var ledgers multi
	flags.Var(&ledgers, "ledger", "この台帳のファイルの記号だけ回す（重ねて指定できる）")
	if flags.Parse(args[2:]) != nil {
		return exitUsage
	}
	abs, err := filepath.Abs(*root)
	if err != nil || (args[0] != "mutants" && *base == "") {
		say(stderr, usageText+"（--base が要る）")
		return exitUsage
	}
	switch args[0] {
	case "property":
		return finish(stdout, "性質の台帳の通過判定", Verify(abs, *base, !*noBase, run))
	case "mutants":
		if *when != "pr" {
			say(stdout, "変異は PR の前（--stage pr）だけで回す。この指定では飛ばした")
			return exitOK
		}
		return finish(stdout, "性質の変異", RunAll(stdout, run, abs, *only, ledgers))
	}
	return runFindings(abs, stdout, stderr, run, findingsArgs{*base, *body, *ids, *unloadable, *known, *agent, *noBase})
}

type findingsArgs struct {
	base, body, ids, unloadable, known string
	agent, noBase                      bool
}

func runFindings(root string, stdout, stderr io.Writer, run Exec, a findingsArgs) int {
	req := Request{Base: a.base, Agent: a.agent, Known: a.known}
	var problems []string
	switch {
	case a.body != "" && a.ids != "":
		say(stderr, "--body と --ids は片方だけ")
		return exitUsage
	case a.body != "" && a.unloadable != "":
		say(stderr, "--body と --unloadable は片方だけ（本文では欄に書く）")
		return exitUsage
	case a.body != "":
		data, err := os.ReadFile(a.body)
		if err != nil {
			problems = []string{fmt.Sprintf("FL3 本文のファイルを読めない（%s）", err)}
			break
		}
		req.Claimed, problems = BodyIDs(string(data))
		req.CheckClaim = true
		var more []string
		req.Unloadable, more = BodyUnloadable(string(data))
		problems = append(problems, more...)
	case a.ids != "":
		req.CheckClaim, req.Only = true, map[string]bool{}
		for _, id := range strings.Split(a.ids, ",") {
			if id = strings.TrimSpace(id); id != "" {
				req.Claimed = append(req.Claimed, id)
				req.Only[id] = true
			}
		}
	}
	if a.unloadable != "" {
		for _, p := range strings.Split(a.unloadable, ",") {
			if strings.TrimSpace(p) != "" {
				req.Unloadable = append(req.Unloadable, placePath(p))
			}
		}
	}
	if len(problems) == 0 {
		problems = VerifyFindings(root, req, nil, run)
	}
	if len(problems) == 0 && !a.noBase {
		problems = findingsBaseVersion(root, a, run)
	}
	return finish(stdout, "指摘の台帳の通過判定", problems)
}

func findingsBaseVersion(root string, a findingsArgs, run Exec) []string {
	g := Git{Root: root}
	mb, ok := g.mergeBase(a.base)
	if !ok {
		return []string{fmt.Sprintf("FL0 base を取れない（git merge-base HEAD %s）", a.base)}
	}
	args := []string{"findings", "verify", "--base", a.base}
	for _, kv := range [][2]string{{"--body", a.body}, {"--ids", a.ids}, {"--unloadable", a.unloadable}, {"--known", a.known}} {
		if kv[1] != "" {
			args = append(args, kv[0], kv[1])
		}
	}
	if a.agent {
		args = append(args, "--agent")
	}
	return baseVersion(root, g, mb, "FL6 base の版の通過判定が落ちた（この差分の通過判定か変異の口だけが弱い可能性）:\n%s", args, run)
}

func finish(stdout io.Writer, name string, problems []string) int {
	if len(problems) == 0 {
		if name == "性質の変異" {
			say(stdout, "性質の変異: すべて落ちた（合格）")
		} else {
			say(stdout, name+": 合格")
		}
		return exitOK
	}
	if name == "性質の変異" {
		say(stdout, "性質の変異が不合格:")
	} else {
		say(stdout, name+"が落ちた:")
	}
	for _, p := range problems {
		say(stdout, "- "+p)
	}
	return exitFail
}

func say(w io.Writer, text string) {
	_, _ = fmt.Fprintln(w, text) // WHY: 出力先に書けないときは知らせる先が無く、終了コードで伝える
}
