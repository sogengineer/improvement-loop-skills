//declscope:core

package guardsettings

import (
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

const (
	PluginName = "improvement-loop-guards"

	pathForbidden = "*?[]:\n"
	refForbidden  = " ~^:?*[\\"
	repoChars     = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_.-"
)

// WHY: 文字列でない値を文字列に変えて写すと断れなくなるので、文字列かどうかも持つ
type Text struct {
	value  string
	shown  string
	isText bool
}

func NewText(value string) Text {
	return Text{value: value, isText: true}
}

func NotText(shown string) Text {
	return Text{shown: shown}
}

func (t Text) String() string {
	if t.isText {
		return t.value
	}
	return t.shown
}

// WHY: env の値を Values を通さずに作ると、Problems で確かめていない値が設定に入る
type Values struct {
	repo, projectDir, worktreesDir, prefix, mainBranch Text
	uiPaths, uiPrinciples                              Text
	autoMerge, discussionIssues                        bool
	language                                           message.Language
}

func NewValues(repo, projectDir, worktreesDir, prefix, mainBranch, uiPaths, uiPrinciples Text, autoMerge, discussionIssues bool) Values {
	return Values{repo: repo, projectDir: projectDir, worktreesDir: worktreesDir, prefix: prefix, mainBranch: mainBranch,
		uiPaths: uiPaths, uiPrinciples: uiPrinciples, autoMerge: autoMerge, discussionIssues: discussionIssues}
}

func (v Values) In(l message.Language) Values {
	v.language = l
	return v
}

func (v Values) Language() message.Language {
	return v.language
}

func (v Values) ProjectDir() string {
	return v.projectDir.String()
}

type namedText struct {
	key  string
	text Text
}

func (v Values) texts() []namedText {
	return []namedText{{"repo", v.repo}, {"project-dir", v.projectDir}, {"worktrees-dir", v.worktreesDir},
		{"worktree-prefix", v.prefix}, {"main-branch", v.mainBranch}, {"ui-paths-regex", v.uiPaths}, {"ui-principles-file", v.uiPrinciples}}
}

func pathProblem(key, value string) message.Text {
	if value == "" {
		return message.New("%s が空（LOOP_ALLOWED_DIRS が全フォルダに広がるので書かない）", "%s is empty (not written, because LOOP_ALLOWED_DIRS would widen to every folder)", key)
	}
	if !strings.HasPrefix(value, "/") {
		return message.New("%s が絶対パスでない: %s", "%s is not an absolute path: %s", key, Shown(value))
	}
	if strings.ContainsAny(value, pathForbidden) {
		return message.New("%s に分ける字・ワイルドカードの字（* ? [ ] :）がある: %s", "%s contains a separator or wildcard character (* ? [ ] :): %s", key, Shown(value))
	}
	parts := 0
	for _, part := range strings.Split(value, "/") {
		if part == ".." {
			return message.New("%s に .. がある: %s", "%s contains ..: %s", key, Shown(value))
		}
		if part != "" && part != "." {
			parts++
		}
	}
	if parts == 0 {
		return message.New("%s が根（/）そのもの: %s", "%s is the root (/) itself: %s", key, Shown(value))
	}
	return message.Text{}
}

// WHY: git check-ref-format --branch の決まりより緩めると、git が受け付けない名が通る
func BranchProblem(name string) message.Text {
	if name == "" || strings.HasPrefix(name, "-") || name == "HEAD" {
		return message.New("空・- で始まる・HEAD", "empty, starts with -, or is HEAD")
	}
	if strings.Contains(name, "..") || strings.Contains(name, "@{") {
		return message.New(".. か @{ がある", "contains .. or @{")
	}
	for _, c := range name {
		if c < 0x20 || c == 0x7f || strings.ContainsRune(refForbidden, c) {
			return message.New("空白・制御文字・~ ^ : ? * [ \\ のどれかがある", "contains a space, a control character, or one of ~ ^ : ? * [ \\")
		}
	}
	if strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") || strings.HasSuffix(name, ".") || strings.Contains(name, "//") {
		return message.New("/ で始まる・/ か . で終わる・// がある", "starts with /, ends with / or ., or contains //")
	}
	for _, part := range strings.Split(name, "/") {
		if strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return message.New("/ で分けた1つが . で始まるか .lock で終わる", "a part separated by / starts with . or ends with .lock")
		}
	}
	return message.Text{}
}

func prefixOK(prefix string) bool {
	return prefix != "" && prefix != "." && prefix != ".." && !strings.ContainsAny(prefix, pathForbidden+"/")
}

func repoOK(repo string) bool {
	owner, name, _ := strings.Cut(repo, "/")
	if owner == "" || name == "" {
		return false
	}
	for _, c := range owner + name {
		if !strings.ContainsRune(repoChars, c) {
			return false
		}
	}
	return true
}

// WHY: 欠けた値に既定を作ると許す範囲が広がるので、既定は作らない
func (v Values) Problems() []string {
	var wrong []message.Text
	for _, t := range v.texts() {
		if !t.text.isText {
			wrong = append(wrong, message.New("%s は文字列にする: %s", "%s must be a string: %s", t.key, t.text.shown))
		}
	}
	if len(wrong) == 0 {
		wrong = v.valueProblems()
	}
	out := make([]string, 0, len(wrong))
	for _, problem := range wrong {
		out = append(out, problem.In(v.language))
	}
	return out
}

func (v Values) valueProblems() []message.Text {
	var out []message.Text
	for _, p := range []message.Text{pathProblem("project-dir", v.projectDir.value), pathProblem("worktrees-dir", v.worktreesDir.value)} {
		if p != (message.Text{}) {
			out = append(out, p)
		}
	}
	if !prefixOK(v.prefix.value) {
		out = append(out, message.New("worktree-prefix は空でなく、/ と分ける字・ワイルドカードの字（* ? [ ] :）を含まない名前にする: %s",
			"worktree-prefix must be a non-empty name without /, separators, or wildcard characters (* ? [ ] :): %s", Shown(v.prefix.value)))
	}
	if !repoOK(v.repo.value) {
		out = append(out, message.New("repo は <owner>/<name> の形にする: %s", "repo must be in the form <owner>/<name>: %s", Shown(v.repo.value)))
	}
	if why := BranchProblem(v.mainBranch.value); why != (message.Text{}) {
		out = append(out, message.New("main-branch は git のブランチ名の決まりに合う名前にする（%s）: %s", "main-branch must follow the git branch naming rules (%s): %s", why, Shown(v.mainBranch.value)))
	}
	return out
}
