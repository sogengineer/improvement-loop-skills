package domain

import (
	"regexp"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

type PreflightKind string

// WHY: guards は Try でなくエンジンの InstallGuards で回す。Try に渡すと何も確かめずに通る
const (
	PreflightGuards PreflightKind = "guards"
	PreflightWrite  PreflightKind = "write"
	PreflightCommit PreflightKind = "commit"
	PreflightPush   PreflightKind = "push"
	PreflightAuth   PreflightKind = "github_auth"
	PreflightTool   PreflightKind = "tool"
)

const (
	preflightWhyChars = 200
	preflightBash     = "Bash"
)

// WHY: 読むだけのコマンド。エージェントがどのステップでも使うので、ガードに断られれば無人で進めない
var preflightReadOnly = []string{"git status", "git log -1", "git diff HEAD", "gh pr view"}

var preflightToolText = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9_]*)\((.*)\)$`)

type PreflightOperation struct {
	kind  PreflightKind
	tool  string
	input string
	added bool
}

func NewPreflightOperation(kind PreflightKind) PreflightOperation {
	return PreflightOperation{kind: kind}
}

func NewPreflightDenied(text string) PreflightOperation {
	op := PreflightOperation{kind: PreflightTool, input: strings.TrimSpace(text), added: true}
	if m := preflightToolText.FindStringSubmatch(op.input); m != nil {
		op.tool, op.input = m[1], m[2]
	}
	return op
}

func (o PreflightOperation) Kind() PreflightKind { return o.kind }
func (o PreflightOperation) Tool() string        { return o.tool }
func (o PreflightOperation) Input() string       { return o.input }

// WHY: 断られた操作そのもの（text・input）は字の一致で数えるので、言葉を替えるのは前に付ける説明だけ
func (o PreflightOperation) Label() message.Text {
	switch o.kind {
	case PreflightGuards:
		return message.New("エージェントのガードを入れる（install-guards）", "install the agent guards (install-guards)")
	case PreflightWrite:
		return message.New("worktree への書き込み", "write to a worktree")
	case PreflightCommit:
		return message.New("コミット", "commit")
	case PreflightPush:
		return message.New("作業ブランチへの push", "push to a working branch")
	case PreflightAuth:
		return message.New("GitHub の認証", "GitHub authentication")
	}
	text := o.input
	if o.tool != "" {
		text = o.tool + "(" + o.input + ")"
	}
	if o.added {
		return message.New("前に断られた操作 %s", "previously refused operation %s", text)
	}
	return message.New("読むだけのコマンド %s", "read-only command %s", o.input)
}

func PreflightOperations(denied []string) []PreflightOperation {
	ops := []PreflightOperation{NewPreflightOperation(PreflightWrite), NewPreflightOperation(PreflightCommit), NewPreflightOperation(PreflightPush), NewPreflightOperation(PreflightAuth)}
	for _, cmd := range preflightReadOnly {
		ops = append(ops, PreflightOperation{kind: PreflightTool, tool: preflightBash, input: cmd})
	}
	seen := map[string]bool{}
	for _, text := range denied {
		if text = strings.TrimSpace(text); text != "" && !seen[text] {
			seen[text] = true
			ops = append(ops, NewPreflightDenied(text))
		}
	}
	return ops
}

type PreflightFailure struct {
	op  PreflightOperation
	why string
}

func NewPreflightFailure(op PreflightOperation, why string) PreflightFailure {
	why = strings.Join(strings.Fields(why), " ")
	if r := []rune(why); len(r) > preflightWhyChars {
		why = string(r[:preflightWhyChars]) + "…"
	}
	return PreflightFailure{op: op, why: why}
}

func PreflightNote(failures []PreflightFailure) message.Text {
	parts := make([]message.Text, 0, len(failures))
	for _, f := range failures {
		parts = append(parts, message.New("%s（%s）", "%s (%s)", f.op.Label(), f.why))
	}
	return message.New("事前点検で、無人で進めるのに要る操作が断られたので、ループを始めていません。エージェントは起こしておらず、トークンは使っていません。"+
		"断られた操作: %s。断られないように権限かガードの設定を直してから、ループを再開してください。",
		"The preflight check found that operations needed to run unattended were refused, so the loop has not started. "+
			"No agent was launched and no tokens were used. Refused operations: %s. "+
			"Fix the permissions or guard settings so they are allowed, then resume the loop.", PreflightList(parts))
}

// WHY: 間に置く字も言語で違うので、先に1つの言語にしてから並べると、もう片方の言語の並びが作れない
func PreflightList(items []message.Text) message.Text {
	var out message.Text
	for i, label := range items {
		if i == 0 {
			out = label
			continue
		}
		out = message.New("%s、%s", "%s, %s", out, label)
	}
	return out
}

// WHY: Claude Code の deny の書き方と違えると、実際は断られる操作が空打ちで通る（~ と ** は未対応）
func PreflightDenyMatches(rule string, op PreflightOperation) bool {
	m := preflightToolText.FindStringSubmatch(strings.TrimSpace(rule))
	if m == nil {
		return op.tool != "" && strings.TrimSpace(rule) == op.tool
	}
	if op.tool != "" && m[1] != op.tool {
		return false
	}
	pattern := m[2]
	if strings.HasSuffix(pattern, ":*") {
		pattern = strings.TrimSuffix(pattern, ":*") + "*"
	}
	quoted := make([]string, 0, strings.Count(pattern, "*")+1)
	for _, piece := range strings.Split(pattern, "*") {
		quoted = append(quoted, regexp.QuoteMeta(piece))
	}
	return regexp.MustCompile(`(?s)^` + strings.Join(quoted, `.*`) + `$`).MatchString(op.input)
}
