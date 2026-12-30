//declscope:core

package boardview

import "github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"

const (
	ApproveRequired = "required"
	ApproveOptional = "optional"
)

type Approval struct {
	Needed bool   `json:"needed"`
	State  string `json:"state"`
	At     *int64 `json:"at"`
}

type MergeItem struct {
	Loop   string       `json:"loop"`
	Lane   string       `json:"lane"`
	Result pulls.Result `json:"result"`
}

type MergeBatch struct {
	ID      int64       `json:"id"`
	Phase   string      `json:"phase"`
	Items   []MergeItem `json:"items"`
	EndedAt *int64      `json:"endedAt"`
}

type Pull struct {
	Repo     string    `json:"repo"`
	Number   int       `json:"number"`
	URL      string    `json:"url"`
	State    string    `json:"state"`
	Draft    bool      `json:"draft"`
	Conflict string    `json:"conflict"`
	Checks   string    `json:"checks"`
	Head     string    `json:"head"`
	Base     string    `json:"base"`
	Queue    bool      `json:"-"`
	Files    int       `json:"files"`
	OpenedAt int64     `json:"openedAt"`
	EndedAt  *int64    `json:"endedAt"`
	Approve  *Approval `json:"approve"`
	Blocked  string    `json:"blocked"`
	BaseHead string    `json:"-"`
	BaseAt   *int64    `json:"-"`
}

type LoopPull struct {
	Loop string `json:"loop"`
	Lane string `json:"lane"`
	Pull
}

type Pulls struct {
	Schema  int        `json:"schema"`
	Pulls   []LoopPull `json:"pulls"`
	Unknown []string   `json:"unknown"`
	// WHY: 画面の契約は欄の省略を許さないので、マージできない起動でも false と null を出す
	CanMerge bool        `json:"canMerge"`
	Merging  *MergeBatch `json:"merging"`
}

type CheckRun struct {
	Name  string `json:"name"`
	State string `json:"state"`
}

type PullDetail struct {
	Pull
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	Additions int        `json:"additions"`
	Deletions int        `json:"deletions"`
	Runs      []CheckRun `json:"runs"`
	// WHY: 画面で本文から判定し直すと、Go の目印の読みとずれる
	Video pulls.VideoState `json:"video"`
	// WHY: 外すときに返させ、見た後に替わった動画を消さない
	VideoMark string `json:"videoMark,omitempty"`
}

// WHY: 打ち切りに付けると、捨てた変更の PR を書き換える
func (t Theme) TakesVideo() bool { return t.State == stateAwaiting || t.State == stateMerged }

type ThemePulls struct {
	Schema  int          `json:"schema"`
	Pulls   []PullDetail `json:"pulls"`
	Unknown []string     `json:"unknown"`
}

type PullReader interface {
	Pulls(repo string, numbers []int) (found []Pull, ok bool)
	Details(repo string, numbers []int) (found []PullDetail, ok bool)
}
