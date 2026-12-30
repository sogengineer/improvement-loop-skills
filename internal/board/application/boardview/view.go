//declscope:core

package boardview

import (
	"context"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

const Schema = 2

type Queued struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	At    int64  `json:"at"`
}

// WHY: 画面の契約は欄の省略を許さないので、omitempty を付けない
type Board struct {
	Schema int    `json:"schema"`
	Now    int64  `json:"now"`
	Loops  []Loop `json:"loops"`
}

type Loop struct {
	Key     string  `json:"key"`
	Name    *string `json:"name"`
	Repo    Label   `json:"repo"`
	Project Label   `json:"project"`
	Approve string  `json:"approve"`
	Talks   bool    `json:"talks"`
	View    *View   `json:"view"`
}

type Label struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// WHY: 集める側と配る側の間の口。Loop の View は配る側が Read から作るので、空で渡す
type LoopSource struct {
	Loop   Loop
	Config string
	Read   func() (Snapshot, error)
	// WHY: コミットの1行目を聞く口。無ければ1行目を出さない
	Subjects func(hashes []string) map[string]string
	// WHY: ぶつかった所を git に聞く口。無ければ、調べられなかった扱いにする
	Conflicts func(base, head string, l message.Language) PullConflicts
	Place     func(title, body string) error
	Cancel    func(name string) error
	// WHY: 会話の相手を起こす口。無ければ会話を開けない
	Talk func(ctx context.Context, about []byte) ([]byte, error)
}

type View struct {
	StartedAt  *int64     `json:"startedAt"`
	Round      Round      `json:"round"`
	Runner     Runner     `json:"runner"`
	Turns      int        `json:"turns"`
	RoundTurns []Turn     `json:"roundTurns"`
	Steps      []Step     `json:"steps"`
	Figures    Figures    `json:"figures"`
	Themes     []Theme    `json:"themes"`
	Past       []Theme    `json:"past"`
	Deferred   []Deferred `json:"deferred"`
	Queued     []Queued   `json:"queued"`
	NextRound  bool       `json:"nextRound"`
}

type Round struct {
	Number int    `json:"number"`
	Phase  string `json:"phase"`
	Since  *int64 `json:"since"`
}

type Runner struct {
	State     string  `json:"state"`
	Running   int     `json:"running"`
	SignalAt  *int64  `json:"signalAt"`
	ResumeAt  *int64  `json:"resumeAt"`
	Why       *string `json:"why"`
	CanHalt   bool    `json:"canHalt"`
	CanResume bool    `json:"canResume"`
}

type Step struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Minutes *int   `json:"minutes"`
}

type Figures struct {
	Adopted       int      `json:"adopted"`
	PRs           int      `json:"prs"`
	Untouched     int      `json:"untouched"`
	MedianMinutes *int     `json:"medianMinutes"`
	Tokens        []Tokens `json:"tokens"`
	Asks          int      `json:"asks"`
	AnswerMinutes int      `json:"answerMinutes"`
	Restarts      int      `json:"restarts"`
	Reschedules   int      `json:"reschedules"`
}

type Tokens struct {
	Model string `json:"model"`
	PerPR int64  `json:"perPr"`
}

type Theme struct {
	Lane         string    `json:"lane"`
	Title        string    `json:"title"`
	Step         string    `json:"step"`
	State        string    `json:"state"`
	Since        int64     `json:"since"`
	Lap          int       `json:"lap"`
	WakeAt       *int64    `json:"wakeAt"`
	Forecast     *Forecast `json:"forecast"`
	Turns        []Turn    `json:"turns"`
	Received     *Received `json:"received"`
	PRs          []PR      `json:"prs"`
	EndedAt      *int64    `json:"endedAt"`
	AbandonedWhy *string   `json:"abandonedWhy"`
	Human        bool      `json:"human"`
	Summary      *string   `json:"summary"`
	Started      bool      `json:"started"`
	Slices       *Slices   `json:"slices"`
	Steers       int       `json:"steers"`
	Pulling      bool      `json:"-"`
}

type Slices struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

type Forecast struct {
	At      *int64 `json:"at"`
	Minutes *int   `json:"minutes"`
}

type Station struct {
	Step    string `json:"step"`
	Lap     int    `json:"lap"`
	State   string `json:"state"`
	Minutes *int   `json:"minutes"`
	At      *int64 `json:"at"`
}

type Turn struct {
	Lane       string      `json:"lane"`
	Kind       string      `json:"kind"`
	At         int64       `json:"at"`
	Question   *Question   `json:"question"`
	Escalation *Escalation `json:"escalation"`
}

type Question struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Premise     string   `json:"premise"`
	Choices     []Choice `json:"choices"`
	Recommended string   `json:"recommended"`
	Why         string   `json:"why"`
	Quit        string   `json:"quit"`
}

type Choice struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Effect string `json:"effect"`
}

type Escalation struct {
	Title string `json:"title"`
	What  string `json:"what"`
	Retry string `json:"retry"`
	Tries int    `json:"tries"`
	Quit  string `json:"quit"`
}

type Received struct {
	Kind string `json:"kind"`
	At   int64  `json:"at"`
}

type PR struct {
	Number *int    `json:"number"`
	URL    *string `json:"url"`
	State  string  `json:"state"`
	Checks string  `json:"checks"`
	Order  *int    `json:"order"`
	After  []int   `json:"after"`
}

type Deferred struct {
	Title      string `json:"title"`
	Reconsider string `json:"reconsider"`
}
