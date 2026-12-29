//declscope:core

package guardsettings

import (
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

const (
	Marketplace    = "improvement-loop-skills"
	mainBranchSlot = "<main-branch>"
)

// WHY: フォルダから読むと、場所を渡さない起動が始まらず、指す先しだいで禁止の一覧が別の物に替わる
func DenyTemplate() []string {
	return []string{
		"Read(.env)", "Read(.env.*)", "Edit(.env)", "Edit(.env.*)", "Read(~/.ssh/**)", "Read(~/.aws/**)", "Read(~/.config/gh/**)",
		"Bash(git push --force *)", "Bash(git push * --force)", "Bash(git push * --force *)",
		"Bash(git push -f *)", "Bash(git push * -f)", "Bash(git push * -f *)",
		"Bash(git push --delete *)", "Bash(git push * --delete *)",
		"Bash(git push * " + mainBranchSlot + ")", "Bash(git push *:" + mainBranchSlot + ")",
	}
}

type envVar struct {
	key   string
	value string
}

type Wanted struct {
	plugin   string
	env      []envVar
	deny     []string
	language message.Language
}

func (w Wanted) Plugin() string {
	return w.plugin
}

func PluginID(marketplace string) string {
	return PluginName + "@" + marketplace
}

// WHY: 画面の型と原則の写しはフックの既定で足りるので、設定に値があるときだけ書く
func (v Values) env() []envVar {
	flag := func(on bool) string {
		if on {
			return "1"
		}
		return "0"
	}
	out := []envVar{
		{"LOOP_ALLOWED_DIRS", strings.TrimRight(v.worktreesDir.value, "/") + "/" + v.prefix.value + "*:" + v.projectDir.value},
		{"LOOP_REPO", v.repo.value},
		{"LOOP_ALLOW_MERGE", flag(v.autoMerge)},
		{"LOOP_ALLOW_ISSUES", flag(v.discussionIssues)},
	}
	if v.uiPaths.value != "" {
		out = append(out, envVar{"LOOP_UI_PATHS_REGEX", v.uiPaths.value})
	}
	if v.uiPrinciples.value != "" {
		out = append(out, envVar{"LOOP_UI_PRINCIPLES_FILE", v.uiPrinciples.value})
	}
	return out
}

func (v Values) Wanted(marketplace string, denyTemplate []string) Wanted {
	seen := map[string]bool{}
	var deny []string
	for _, rule := range denyTemplate {
		filled := strings.ReplaceAll(rule, mainBranchSlot, v.mainBranch.value)
		if !seen[filled] {
			seen[filled] = true
			deny = append(deny, filled)
		}
	}
	return Wanted{plugin: PluginID(marketplace), env: v.env(), deny: deny, language: v.language}
}

// WHY: ここから外した鍵は、違う値が残っていても書き込みを止めず、その範囲のまま回る
func scopeKey(key string) bool {
	switch key {
	case "LOOP_ALLOWED_DIRS", "LOOP_REPO", "LOOP_ALLOW_MERGE", "LOOP_ALLOW_ISSUES":
		return true
	}
	return false
}
