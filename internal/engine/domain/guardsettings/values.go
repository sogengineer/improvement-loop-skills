//declscope:core

package guardsettings

import (
	"fmt"
	"strings"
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
}

func NewValues(repo, projectDir, worktreesDir, prefix, mainBranch, uiPaths, uiPrinciples Text, autoMerge, discussionIssues bool) Values {
	return Values{repo: repo, projectDir: projectDir, worktreesDir: worktreesDir, prefix: prefix, mainBranch: mainBranch,
		uiPaths: uiPaths, uiPrinciples: uiPrinciples, autoMerge: autoMerge, discussionIssues: discussionIssues}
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

func pathProblem(key, value string) string {
	if value == "" {
		return key + " が空（LOOP_ALLOWED_DIRS が全フォルダに広がるので書かない）"
	}
	if !strings.HasPrefix(value, "/") {
		return fmt.Sprintf("%s が絶対パスでない: %s", key, Shown(value))
	}
	if strings.ContainsAny(value, pathForbidden) {
		return fmt.Sprintf("%s に分ける字・ワイルドカードの字（* ? [ ] :）がある: %s", key, Shown(value))
	}
	parts := 0
	for _, part := range strings.Split(value, "/") {
		if part == ".." {
			return fmt.Sprintf("%s に .. がある: %s", key, Shown(value))
		}
		if part != "" && part != "." {
			parts++
		}
	}
	if parts == 0 {
		return fmt.Sprintf("%s が根（/）そのもの: %s", key, Shown(value))
	}
	return ""
}

// WHY: git check-ref-format --branch の決まりより緩めると、git が受け付けない名が通る
func BranchProblem(name string) string {
	if name == "" || strings.HasPrefix(name, "-") || name == "HEAD" {
		return "空・- で始まる・HEAD"
	}
	if strings.Contains(name, "..") || strings.Contains(name, "@{") {
		return ".. か @{ がある"
	}
	for _, c := range name {
		if c < 0x20 || c == 0x7f || strings.ContainsRune(refForbidden, c) {
			return "空白・制御文字・~ ^ : ? * [ \\ のどれかがある"
		}
	}
	if strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") || strings.HasSuffix(name, ".") || strings.Contains(name, "//") {
		return "/ で始まる・/ か . で終わる・// がある"
	}
	for _, part := range strings.Split(name, "/") {
		if strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return "/ で分けた1つが . で始まるか .lock で終わる"
		}
	}
	return ""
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
	var wrong []string
	for _, t := range v.texts() {
		if !t.text.isText {
			wrong = append(wrong, fmt.Sprintf("%s は文字列にする: %s", t.key, t.text.shown))
		}
	}
	if len(wrong) > 0 {
		return wrong
	}
	var out []string
	for _, p := range []string{pathProblem("project-dir", v.projectDir.value), pathProblem("worktrees-dir", v.worktreesDir.value)} {
		if p != "" {
			out = append(out, p)
		}
	}
	if !prefixOK(v.prefix.value) {
		out = append(out, fmt.Sprintf("worktree-prefix は空でなく、/ と分ける字・ワイルドカードの字（* ? [ ] :）を含まない名前にする: %s", Shown(v.prefix.value)))
	}
	if !repoOK(v.repo.value) {
		out = append(out, fmt.Sprintf("repo は <owner>/<name> の形にする: %s", Shown(v.repo.value)))
	}
	if why := BranchProblem(v.mainBranch.value); why != "" {
		out = append(out, fmt.Sprintf("main-branch は git のブランチ名の決まりに合う名前にする（%s）: %s", why, Shown(v.mainBranch.value)))
	}
	return out
}
