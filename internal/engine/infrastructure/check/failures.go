//declscope:core

package check

import (
	"regexp"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

const (
	failureSection  = "## 落ちた検査"
	heldHead        = "流していない: "
	excerptIndent   = "  "
	failureLinesMax = 60
	failureKeep     = 2
)

var (
	heldRequired = regexp.MustCompile(`^(.+?)（(.+) の成果が無い）$`)
	heldDeps     = regexp.MustCompile(`^(.+?)（(.+) の依存が入っていない）$`)
)

type failureBlock struct {
	ja, en string
	lines  []string
}

// WHY: 共通の抜粋は全体から行を取るので、前の方で落ちた検査が後ろの出力に押し出される
func failureList(out string) (message.Text, bool) {
	lines := strings.Split(out, "\n")
	start := -1
	for i, l := range lines {
		if strings.TrimRight(l, "\r") == failureSection {
			start = i
		}
	}
	if start < 0 {
		return message.Rendered("", ""), false
	}
	var failed []*failureBlock
	var held []failureBlock
	for _, l := range lines[start+1:] {
		l = strings.TrimRight(l, "\r")
		if name, ok := strings.CutPrefix(l, failureHead); ok {
			failed = append(failed, &failureBlock{ja: name, en: failureExit.ReplaceAllString(name, " (exit code $1)")})
		} else if why, ok := strings.CutPrefix(l, heldHead); ok {
			held = append(held, failureBlock{ja: l, en: "Not run: " + heldEnglish(why)})
		} else if strings.HasPrefix(l, excerptIndent) && len(failed) > 0 {
			failed[len(failed)-1].lines = append(failed[len(failed)-1].lines, l)
		}
	}
	if len(failed) == 0 {
		return message.Rendered("", ""), false
	}
	// WHY: 検査が多くて上限を超えても、見出しとコマンドの行と違反の1行は削らない
	share := max(failureKeep, (failureLinesMax-len(held))/len(failed)-1)
	var ja, en []string
	for _, f := range failed {
		kept := keepTelling(f.lines, share)
		ja = append(append(ja, f.ja), kept...)
		en = append(append(en, f.en), kept...)
	}
	for _, h := range held {
		ja, en = append(ja, h.ja), append(en, h.en)
	}
	return message.Rendered(strings.Join(ja, "\n"), strings.Join(en, "\n")), true
}

// WHY: 先頭から取ると、進行状況の行が長い検査は違反の行が依頼文から消える
func keepTelling(lines []string, n int) []string {
	if len(lines) <= n {
		return lines
	}
	picked := map[int]bool{0: true} // WHY: 先頭はどのコマンドで落ちたかの行
	for _, telling := range []*regexp.Regexp{placeLine, errorLine} {
		for i, l := range lines {
			if len(picked) < n && telling.MatchString(strings.TrimPrefix(l, excerptIndent)) {
				picked[i] = true
			}
		}
	}
	// WHY: 知らない道具の違反は形で見分けられないので、残りは末尾から埋める
	for i := len(lines) - 1; i > 0 && len(picked) < n; i-- {
		picked[i] = true
	}
	var kept []string
	for i, l := range lines {
		if picked[i] {
			kept = append(kept, l)
		}
	}
	return kept
}

func heldEnglish(why string) string {
	if m := heldRequired.FindStringSubmatch(why); m != nil {
		return m[1] + " (needs " + m[2] + ")"
	}
	if m := heldDeps.FindStringSubmatch(why); m != nil {
		return m[1] + " (needs the dependencies installed by " + m[2] + ")"
	}
	return why
}
