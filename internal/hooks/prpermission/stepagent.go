//declscope:core

package prpermission

import (
	"regexp"
	"strings"
)

const stepAgentReason = "エンジンが起こしたエージェントは、PR のマージも draft の解除もしない。マージは人が Loop Board か GitHub で行う。"

var (
	pullChange  = regexp.MustCompile(`\bgh(?:\s+(?:-R|--repo)[=\s]?\S+)*\s+pr(?:\s+(?:-R|--repo)[=\s]?\S+)*\s+(?:merge|ready)\b`)
	apiCall     = regexp.MustCompile(`\bgh\s+api\b`)
	apiChange   = regexp.MustCompile(`/merge\b|mergePullRequest|markPullRequestReadyForReview|enablePullRequestAutoMerge`)
	heredocMark = regexp.MustCompile(`(?:^|[^<])<<-?[ \t]*\\?['"]?([A-Za-z_][A-Za-z0-9_]*)`)
	quotedPart  = regexp.MustCompile(`(?:sh\s+-[a-z]*c\s+)?(?:'[^']*'|"(?:\\.|[^"\\])*")`)
)

// WHY: 字の型で、エージェントのうっかりを止める物。スクリプトのファイルや変数の中までは読まない
func (j judge) refusesStepAgent(cmd string) bool {
	if j.env["LOOP_STEP_AGENT"] != "1" || j.enabled("LOOP_ALLOW_MERGE") {
		return false
	}
	text := withoutHeredocs(strings.ReplaceAll(cmd, "\\\n", " "))
	bare := quotedPart.ReplaceAllStringFunc(text, withoutProse)
	return pullChange.MatchString(bare) || apiCall.MatchString(bare) && apiChange.MatchString(text)
}

// WHY: 引用の中の文を命令と読むと、コミットの文に書いただけの gh を断る。sh -c と置換の中は実行されるので残す
func withoutProse(part string) string {
	at := strings.IndexAny(part, `'"`)
	inner := part[at+1 : len(part)-1]
	runs := at > 0 || part[0] == '"' && strings.ContainsAny(inner, "$`")
	if runs || !strings.ContainsAny(inner, " \t\n") {
		return part[:at] + inner
	}
	return "_"
}

// WHY: 閉じていないヒアドキュメントで残りを落とすと、その後ろの gh が素通りする
func withoutHeredocs(text string) string {
	lines := strings.Split(text, "\n")
	kept, marks := make([]string, 0, len(lines)), []string(nil)
	for _, line := range lines {
		if len(marks) > 0 {
			if strings.TrimLeft(line, "\t") == marks[0] {
				marks = marks[1:]
			}
			continue
		}
		kept = append(kept, line)
		for _, m := range heredocMark.FindAllStringSubmatch(line, -1) {
			marks = append(marks, m[1])
		}
	}
	if len(marks) > 0 {
		return text
	}
	return strings.Join(kept, "\n")
}
