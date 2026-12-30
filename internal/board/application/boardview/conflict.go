//declscope:core

package boardview

import (
	"regexp"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/wording"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

const spotsShown = 5

var mergedPull = regexp.MustCompile(`^Merge pull request #([0-9]+) from `)

type ThemeConflicts struct {
	Schema int             `json:"schema"`
	Known  bool            `json:"known"`
	Pulls  []PullConflicts `json:"pulls"`
}

type PullConflicts struct {
	Number    int            `json:"number"`
	Known     bool           `json:"known"`
	MovedAt   *int64         `json:"movedAt"`
	Files     []ConflictFile `json:"files"`
	More      int            `json:"more"`
	Documents int            `json:"documents"`
}

type ConflictFile struct {
	Path   string   `json:"path"`
	Mine   []string `json:"mine"`
	Theirs []string `json:"theirs"`
}

// WHY: 文書のファイル名は画面に出さない決まり。パスを渡すと、画面の側の消し忘れで出る
func ConflictsIn(paths []string) PullConflicts {
	out := PullConflicts{Known: true, Files: []ConflictFile{}}
	for _, p := range paths {
		switch {
		case strings.HasSuffix(strings.ToLower(p), ".md"):
			out.Documents++
		case len(out.Files) < spotsShown:
			out.Files = append(out.Files, ConflictFile{Path: p})
		default:
			out.More++
		}
	}
	return out
}

// WHY: 整える処理はかっこの中の記号を消すので、PR の番号は整えた後に付ける
func CommitTitle(subject, body string, l message.Language) string {
	m := mergedPull.FindStringSubmatch(subject)
	if m == nil {
		return wording.Clean(subject, l)
	}
	title, _, _ := strings.Cut(strings.TrimSpace(body), "\n")
	return wording.Clean(title, l) + message.New("（#%s）", " (#%s)", m[1]).In(l)
}
