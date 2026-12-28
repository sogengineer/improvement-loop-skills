//declscope:core

package prpermission

import (
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/hooks/hookio"
	"github.com/sogengineer/improvement-loop-skills/internal/hooks/shlex"
	"github.com/sogengineer/improvement-loop-skills/internal/pyjson"
)

const safeASCII = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789 _-./:,@+='\""

var (
	wordStartEquals = regexp.MustCompile(`(?:^|` + hookio.SpaceClass + `)['"]?=`)
	gitPush         = regexp.MustCompile(`^` + hookio.SpaceClass + `*git` + hookio.SpaceClass + `+push(?:` + hookio.SpaceClass + `|$)`)
	handledForm     = regexp.MustCompile(`(?:^|&&|\|\|?|;)` + hookio.SpaceClass + `*(?:git` + hookio.SpaceClass + `+push(?:` +
		hookio.SpaceClass + `|$)|gh` + hookio.SpaceClass + `+(?:pr|issue)` + hookio.SpaceClass + `+` + hookio.NotSpaceClass + `)`)
	issueActions = map[string]bool{"create": true, "comment": true, "close": true, "reopen": true, "edit": true, "list": true, "view": true}
	prWrites     = map[string]bool{"create": true, "comment": true, "edit": true}
)

const (
	pushReason = "git push は確認を省かない。PR に出す push は核の 7.publish が出し口（設定の publish-command）を通して行う。" +
		"担当は push しない（本文のファイルと題名を返すだけ）"
	prWriteReason = "gh pr create・comment・edit は確認を省かない。PR は核の 7.publish が出し口（設定の publish-command）で必ず draft で出し、" +
		"エビデンスは本文の末尾に入れる。担当は GitHub に触らず、本文のファイルと題名を返す"
)

type judge struct{ env hookio.Env }

func (j judge) cwdMatches(cwd, entry string) (bool, error) {
	if strings.HasSuffix(entry, "*") {
		parent, prefix := hookio.Split(entry[:len(entry)-1])
		if cwd == "" {
			return false, nil
		}
		rel, err := hookio.Relpath(cwd, parent)
		if err != nil {
			return false, err
		}
		first := strings.Split(rel, "/")[0]
		return first != "." && first != ".." && strings.HasPrefix(first, prefix), nil
	}
	common, ok := hookio.Commonpath(cwd, entry)
	return ok && common == hookio.Normpath(entry), nil
}

func ghWords(command string) []string {
	words, err := shlex.Split(command)
	if err != nil || len(words) < 3 || words[0] != "gh" || (words[1] != "pr" && words[1] != "issue") {
		return nil
	}
	return words
}

func changesDestination(word string) bool {
	return word == "--repo" || strings.HasPrefix(word, "--repo=") ||
		(strings.HasPrefix(word, "-") && !strings.HasPrefix(word, "--") && strings.Contains(word, "R")) ||
		strings.Contains(word, ":/") || strings.Contains(word, "github.com/")
}

func (j judge) afterLeadingRepo(words []string) ([]string, bool) {
	repo := j.env["LOOP_REPO"]
	if repo != "" && len(words) >= 5 && (words[3] == "--repo" || words[3] == "-R") && words[4] == repo {
		return words[5:], true
	}
	if repo != "" && len(words) > 3 && (words[3] == "--repo="+repo || words[3] == "-R="+repo) {
		return words[4:], true
	}
	return words[3:], false
}

func (j judge) shown(name string) string {
	if v := j.env[name]; v != "" {
		return v
	}
	return "未設定"
}

func (j judge) scopeReason(words []string, cwd any) (string, error) {
	rest, leading := j.afterLeadingRepo(words)
	repo := j.env["LOOP_REPO"]
	if repo == "" {
		repo = "<LOOP_REPO>"
	}
	for _, word := range rest {
		if changesDestination(word) {
			return fmt.Sprintf("別のリポジトリを指しうる語 `%s` がある。宛先は `gh %s %s` の直後の"+
				" `--repo %s` 1つだけで示し、PR・Issue は URL でなく番号で指す。短いフラグに R をまとめない", word, words[1], words[2], repo), nil
		}
	}
	// WHY: 文字列でない cwd は中か外かを決められないので、--repo があっても確認を省かない
	if _, isText := cwd.(string); !isText && cwd != nil {
		return fmt.Sprintf("作業ディレクトリ（cwd）が文字列で渡らなかったので、LOOP_ALLOWED_DIRS（%s）の中かを確かめられない。"+
			"エージェント CLI の作業ディレクトリから、`gh %s %s` の直後に `--repo %s` を置いて実行する", j.shown("LOOP_ALLOWED_DIRS"), words[1], words[2], repo), nil
	}
	inDirs, err := j.cwdInDirs(cwd)
	if err != nil {
		return "", err
	}
	if inDirs || leading {
		return "", nil
	}
	return fmt.Sprintf("作業ディレクトリ `%s` が LOOP_ALLOWED_DIRS（%s）の外。"+
		"中のディレクトリから実行するか、`gh %s %s` の直後に `--repo %s` を置く", hookio.PyStr(cwd), j.shown("LOOP_ALLOWED_DIRS"), words[1], words[2], repo), nil
}

func (j judge) issueWideningReason(words []string) string {
	rest, _ := j.afterLeadingRepo(words)
	for _, word := range rest {
		short := strings.HasPrefix(word, "-") && !strings.HasPrefix(word, "--")
		if word == "--web" || word == "--search" || strings.HasPrefix(word, "--web=") || strings.HasPrefix(word, "--search=") ||
			(short && (strings.Contains(word, "w") || strings.Contains(word, "S"))) {
			return fmt.Sprintf("`%s` は確認を省かない（--web・-w はブラウザを開くだけで結果が残らず、--search・-S はほかのリポジトリを引ける）。"+
				"--web は外し、絞り込みは --label・--state・--assignee などで行う。w・S を含む短いフラグは長い形で書く", word)
		}
	}
	digits := 0
	for _, w := range rest {
		if hookio.IsDigits(strings.TrimLeft(w, "+")) {
			digits++
		}
	}
	if words[2] == "edit" && digits > 1 {
		return "gh issue edit に数字だけの語が2つ以上ある。Issue は1回に1つだけ書き換え、" +
			"数字だけの値は --milestone=3 のように = でつなぐ"
	}
	return ""
}

func (j judge) cwdInDirs(value any) (bool, error) {
	if !hookio.Truthy(value) {
		return false, nil
	}
	cwd, err := hookio.Str(value)
	if err != nil {
		return false, err
	}
	if !hookio.IsAbs(cwd) {
		return false, nil
	}
	for _, d := range strings.Split(j.env["LOOP_ALLOWED_DIRS"], ":") {
		if d == "" {
			continue
		}
		matched, err := j.cwdMatches(hookio.Normpath(cwd), d)
		if err != nil || matched {
			return matched, err
		}
	}
	return false, nil
}

func (j judge) enabled(name string) bool {
	switch strings.ToLower(hookio.Strip(j.env[name])) {
	case "1", "true", "yes":
		return true
	}
	return false
}

func shownChar(r rune) string {
	switch {
	case r == '\t':
		return `'\t'`
	case r == '\n':
		return `'\n'`
	case r == '\r':
		return `'\r'`
	case r < 0x20 || r == 0x7f:
		return fmt.Sprintf(`'\x%02x'`, r)
	}
	return string(r)
}

func command(payload map[string]any) (any, error) {
	input, err := hookio.MustDict(hookio.Get(payload, "tool_input", map[string]any{}))
	if err != nil {
		return nil, err
	}
	return hookio.Get(input, "command", ""), nil
}

func (j judge) decide(payload map[string]any) (bool, string, error) {
	raw, err := command(payload)
	if err != nil {
		return false, "", err
	}
	cwd := hookio.Get(payload, "cwd", "")
	if !hookio.Truthy(raw) {
		return false, "", nil
	}
	cmd, err := hookio.Str(raw)
	if err != nil {
		return false, "", err
	}
	return j.decideCommand(cmd, cwd)
}

func (j judge) decideCommand(cmd string, cwd any) (bool, string, error) {
	seen := map[rune]bool{}
	var unsafe []rune
	for _, r := range cmd {
		if r < 128 && !strings.ContainsRune(safeASCII, r) && !seen[r] {
			seen[r] = true
			unsafe = append(unsafe, r)
		}
	}
	if len(unsafe) > 0 {
		sort.Slice(unsafe, func(a, b int) bool { return unsafe[a] < unsafe[b] })
		shown := make([]string, len(unsafe))
		for i, r := range unsafe {
			shown[i] = shownChar(r)
		}
		return false, fmt.Sprintf("使えない記号 %s を含む（連結・置換・展開・リダイレクト・glob はシェルごとに働きが違い、宛先を確かめられないため）。"+
			"本文はファイルに書いて --body-file で渡し、タイトルの記号は全角にする。&&・;・| でつながず1つずつ実行し、"+
			"cd で移らず作業ディレクトリから実行する。$ による展開は使わず値をそのまま書く", strings.Join(shown, " ")), nil
	}
	if wordStartEquals.MatchString(cmd) {
		return false, "語の頭に = がある（zsh がコマンドのパスに置き換えるため）。= は --flag=value のように語の途中にだけ置く", nil
	}
	if gitPush.MatchString(cmd) {
		return false, pushReason, nil
	}
	words := ghWords(cmd)
	if words == nil {
		return false, "gh pr・gh issue の後ろに操作（merge など）を書き、引用符を閉じる", nil
	}
	if inherited := j.env["GH_REPO"]; inherited != "" && inherited != j.env["LOOP_REPO"] {
		return false, fmt.Sprintf("環境変数 GH_REPO（%s）が LOOP_REPO（%s）と違い、宛先を確かめられない。"+
			"人に GH_REPO を外すか LOOP_REPO とそろえてもらう", inherited, j.shown("LOOP_REPO")), nil
	}
	if words[1] == "issue" {
		if !j.enabled("LOOP_ALLOW_ISSUES") {
			return false, "gh issue の操作は LOOP_ALLOW_ISSUES が有効なときだけ確認を省く（いまは無効）。" +
				"discussion-issues が false なら Issue を書かずに先へ進む", nil
		}
		if !issueActions[words[2]] {
			return false, fmt.Sprintf("gh issue %s は確認を省かない。省くのは close, comment, create, edit, list, reopen, view だけ"+
				"（別名の new・ls は使わず正式な名前で書く）", words[2]), nil
		}
		reason, err := j.scopeReason(words, cwd)
		if err != nil {
			return false, "", err
		}
		if reason == "" {
			reason = j.issueWideningReason(words)
		}
		return reason == "", reason, nil
	}
	if prWrites[words[2]] {
		return false, prWriteReason, nil
	}
	if words[2] != "merge" {
		return false, fmt.Sprintf("gh pr %s は確認を省かない。省くのは merge（LOOP_ALLOW_MERGE が有効なとき）だけ", words[2]), nil
	}
	if !j.enabled("LOOP_ALLOW_MERGE") {
		return false, "gh pr merge は LOOP_ALLOW_MERGE が有効なときだけ確認を省く（いまは無効）。" +
			"auto-merge が false ならマージせず、PR を出したところで止める", nil
	}
	reason, err := j.scopeReason(words, cwd)
	return reason == "", reason, err
}

func contextText(reason string) string {
	return "改善ループのフック pr-permission.py は、このコマンドの確認を省かなかった。" +
		"コマンドはエージェント CLI の既定の確認に回り、無人では進まない。\n" +
		"理由と直し方: " + reason + "。"
}

func Main(stdin []byte, env hookio.Env, stdout, _ io.Writer) (int, error) {
	v, ok := hookio.Load(stdin)
	if !ok {
		return 0, nil
	}
	payload, err := hookio.MustDict(v)
	if err != nil {
		return 0, err
	}
	j := judge{env: env}
	raw, err := command(payload)
	if err != nil {
		return 0, err
	}
	cmd, _ := hookio.Or(raw, "").(string)
	if j.refusesStepAgent(cmd) {
		return 0, hookio.Print(stdout, hookio.Deny(stepAgentReason))
	}
	allowed, reason, err := j.decide(payload)
	if err != nil {
		return 0, err
	}
	if allowed {
		return 0, hookio.Print(stdout, hookio.Output(pyjson.Object{
			{Key: "hookEventName", Value: "PreToolUse"},
			{Key: "permissionDecision", Value: "allow"},
			{Key: "permissionDecisionReason", Value: "改善ループで許可した push・PR・Issue の操作"},
		}))
	}
	if reason == "" {
		return 0, nil
	}
	if handledForm.MatchString(cmd) {
		return 0, hookio.Print(stdout, hookio.Context(contextText(reason)))
	}
	return 0, nil
}
