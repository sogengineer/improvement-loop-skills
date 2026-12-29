//declscope:core

package pullflow

import (
	"context"
	"sync"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

var ErrRefused = message.Errorf("GitHub がマージを断った", "GitHub refused the merge")

type Seen struct {
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	Base   string `json:"base"`
	Head   string `json:"head"`
}

// WHY: 取り込む先も比べる。見た後に先が替わると、押した人の思う所と違うブランチに入る
func (s Seen) same(pull boardview.Pull) bool {
	return pull.Base == s.Base && pull.Head == s.Head
}

type Request struct {
	Loop  string `json:"loop"`
	Lane  string `json:"lane"`
	Pulls []Seen `json:"pulls"`
}

type Theme struct {
	Repo    string
	Numbers []int
	Waiting bool
	Pulling bool
}

type GitHub interface {
	// WHY: 控えの値を返すと、確かめた後の push やマージを見落とす
	Fresh(repo string, number int) (boardview.Pull, bool)
	Checks(repo, head string) (pulls.Checks, bool)
	// WHY: 取れないときは空を返す。別の字を返すと、中身の違う PR に Approve が効きうる
	Patch(repo, base, head string) string
	SetDraft(repo string, number int, draft bool) error
	// WHY: 断られたと分かるときだけ ErrRefused を返す。時間切れを混ぜると、後から入る PR を入らないと言う
	Merge(repo string, number int, head string) error
}

type Record interface {
	Marks() ([]pulls.Mark, error)
	Append(pulls.Mark) error
}

type Flow struct {
	GitHub  GitHub
	Record  Record
	Theme   func(loop, lane string) (Theme, bool)
	Needed  func(repo string) bool
	Confirm func(ctx context.Context, pulls int) bool
	Now     func() domain.Instant
	Wait    func(ctx context.Context, span domain.Span) error

	mu     sync.Mutex
	batch  *boardview.MergeBatch
	queued []Request
	ready  bool

	sendingMu sync.Mutex
	sending   []Seen
}
