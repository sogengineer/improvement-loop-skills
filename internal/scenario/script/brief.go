//declscope:core

package script

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// WHY: 本物の雛形やスライスの仕事の文を変えてここを直さないと、何の実行か読めなくなる
var (
	briefStepLine  = regexp.MustCompile(`(?m)^- ステップ: (\w+)（周 (\d+)(?:・テーマ ([^・）]+))?(?:・スライス ([^・）]+))?・(\d+) 回目の試行）`)
	briefFilesLine = regexp.MustCompile(`触るファイル: ([^。\n]+)。`)
	briefSteerLine = regexp.MustCompile(`(?m)^- 人の追加の指定 (steer-\d+): `)
	briefPlaceAt   = regexp.MustCompile(`(?m)^- (?:設計書|PR の本文)を書く場所: (.+)$`)
)

const (
	briefNoFiles = "なし"
	briefEnglish = "英語で書く。"
)

const (
	KeyStep      = "step"
	KeyRound     = "round"
	KeyTheme     = "theme"
	KeySlice     = "slice"
	KeyAttempt   = "attempt"
	KeyReplyPath = "reply_path"
)

type Header struct {
	English   bool
	Place     string
	Step      string
	Round     int
	Theme     string
	Slice     string
	Attempt   int
	ReplyPath string
	Files     []string
	Steers    []string
}

// WHY: 後の節の人の答えにも同じ名前の行があり得るので、最初の値を採る
func ParseHeader(brief string) Header {
	seen := map[string]string{}
	for _, line := range strings.Split(brief, "\n") {
		name, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		if _, dup := seen[name]; !dup {
			seen[name] = strings.TrimSpace(value)
		}
	}
	if m := briefStepLine.FindStringSubmatch(brief); m != nil {
		seen[KeyStep], seen[KeyRound], seen[KeyTheme], seen[KeySlice], seen[KeyAttempt] = m[1], m[2], m[3], m[4], m[5]
	}
	round, _ := strconv.Atoi(seen[KeyRound])     // WHY: 無ければ0（周に依らない）
	attempt, _ := strconv.Atoi(seen[KeyAttempt]) // WHY: 無ければ0（何回目か分からない）
	h := Header{Step: seen[KeyStep], Round: round, Theme: seen[KeyTheme], Slice: seen[KeySlice], Attempt: attempt,
		ReplyPath: seen[KeyReplyPath], English: strings.Contains(brief, briefEnglish)}
	if m := briefFilesLine.FindStringSubmatch(brief); m != nil && m[1] != briefNoFiles {
		h.Files = strings.Split(m[1], "・")
	}
	if m := briefPlaceAt.FindStringSubmatch(brief); m != nil {
		h.Place = m[1]
	}
	for _, m := range briefSteerLine.FindAllStringSubmatch(brief, -1) {
		if !slices.Contains(h.Steers, m[1]) {
			h.Steers = append(h.Steers, m[1])
		}
	}
	return h
}

func (h Header) Lane() string {
	lane := "r" + strconv.Itoa(h.Round)
	if h.Theme != "" {
		lane += "/" + h.Theme
	}
	if h.Slice != "" {
		lane += "/" + h.Slice
	}
	return lane
}
