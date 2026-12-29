//declscope:core

package boardview

import (
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

// WHY: 記録の字を写している。2つは wrap の外から読めず、ずれると英語の画面に日本語が残る
var (
	refusedHeads = []message.Text{
		message.New("main の取り込みで衝突した:", "Merging main hit a conflict:"),
		message.New("CI が落ちた:", "CI failed:"),
		message.New("PR の前の検査が落ちた:", "The checks before the PR failed:"),
		message.New("CI が終わらない:", "CI didn't finish:"),
	}
	movedRefusal = message.New("PR に、ループの出していないコミットが足された。次の試行で取り込んで、検査からやり直す",
		"A commit the loop didn't make was added to the PR. The next attempt takes it in and starts again from checks.")
)

// WHY: 行を選んだ後に替える。先に替えると、失敗の字で選ぶ行が言語で変わる
func refusedLines(lines []string, refused string, l message.Language) []string {
	// WHY: 頭の行だけを訳す。後ろの詳細が同じ字で始まっても、記録の字のまま出す
	first, _, _ := strings.Cut(strings.TrimSpace(refused), "\n")
	first = strings.TrimSpace(first)
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if line == first {
			line = refusedHead(line, l)
		}
		out = append(out, line)
	}
	return out
}

func refusedHead(line string, l message.Language) string {
	if line == movedRefusal.In(message.Japanese) {
		return movedRefusal.In(l)
	}
	for _, head := range refusedHeads {
		if rest, ok := strings.CutPrefix(line, head.In(message.Japanese)); ok {
			return head.In(l) + rest
		}
	}
	return line
}
