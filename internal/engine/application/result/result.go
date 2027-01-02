//declscope:core

package result

import (
	"encoding/json"
	"strings"
)

type Step struct {
	Intake    *Intake    `json:"intake,omitempty"`
	Design    *Design    `json:"design,omitempty"`
	Implement *Implement `json:"implement,omitempty"`
	Check     *Check     `json:"check,omitempty"`
	Review    *Review    `json:"review,omitempty"`
	Accept    *Accept    `json:"accept,omitempty"`
	Publish   *Publish   `json:"publish,omitempty"`
	Retro     *Retro     `json:"retro,omitempty"`
	Questions []Question `json:"questions,omitempty"`
}

type Question struct {
	ID          string   `json:"id"`
	Kind        string   `json:"kind"`
	Title       string   `json:"title"`
	Premise     string   `json:"premise"`
	Choices     []Choice `json:"choices"`
	Recommended string   `json:"recommended"`
	Why         string   `json:"why"`
}

type Choice struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Effect string `json:"effect"`
}

type Answer struct {
	Question string `json:"question"`
	Choice   string `json:"choice"`
	Text     string `json:"text,omitempty"`
}

type Intake struct {
	Requests []Request `json:"requests"`
}

// WHY: 古い記録には Branch と Why が無い。読む側で必須にすると、古い記録が読めなくなる
type Request struct {
	ID             string `json:"id"`
	Title          string `json:"title"`
	Source         string `json:"source"`
	Score          int    `json:"score"`
	Verdict        string `json:"verdict"`
	Theme          string `json:"theme,omitempty"`
	Branch         string `json:"branch,omitempty"`
	Why            string `json:"why,omitempty"`
	ReconsiderWhen string `json:"reconsider_when,omitempty"`
	Remediates     int    `json:"remediates,omitempty"`
}

type Design struct {
	Document     string       `json:"document"`
	Premises     []Premise    `json:"premises"`
	Criteria     []Criterion  `json:"criteria"`
	Slices       []SlicePlan  `json:"slices"`
	SchemaChange bool         `json:"schema_change,omitempty"`
	FormalCheck  *FormalCheck `json:"formal_check,omitempty"`
	Growth       []Growth     `json:"growth,omitempty"`
	Room         *Room        `json:"room,omitempty"`
}

type Growth struct {
	ID     string `json:"id"`
	Amount int    `json:"amount"`
}

// WHY: エンジンが測って書くので返答の形には足さない。数えられなければ Skipped だけが残る
type Room struct {
	Limits  []Limit `json:"limits,omitempty"`
	Skipped string  `json:"skipped,omitempty"`
}

type Limit struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Value int    `json:"value"`
	Limit int    `json:"limit"`
}

// WHY: premises は前提の外れ、criteria は受け入れの条件なので、調べた範囲と反例を入れると両方の意味が壊れる
type FormalCheck struct {
	Verdict         string           `json:"verdict"`
	Reason          string           `json:"reason"`
	Target          string           `json:"target,omitempty"`
	Skip            string           `json:"skip,omitempty"`
	Method          string           `json:"method,omitempty"`
	Range           string           `json:"range,omitempty"`
	Properties      []FormalProperty `json:"properties,omitempty"`
	Counterexamples []Counterexample `json:"counterexamples,omitempty"`
	NotChecked      []string         `json:"not_checked,omitempty"`
}

type FormalProperty struct {
	Text      string `json:"text"`
	Criterion string `json:"criterion"`
	Test      string `json:"test"`
}

type Counterexample struct {
	Order     string `json:"order"`
	State     string `json:"state"`
	Criterion string `json:"criterion"`
	Test      string `json:"test"`
}

type Premise struct {
	Claim string `json:"claim"`
	Miss  string `json:"miss,omitempty"`
}

type Criterion struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	Verify string `json:"verify"`
}

type SlicePlan struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Needs    []string `json:"needs,omitempty"`
	Files    []string `json:"files"`
	Criteria []string `json:"criteria"`
}

type Implement struct {
	Commits      []string       `json:"commits"`
	Files        []string       `json:"files"`
	Merged       bool           `json:"merged"`
	Conflicts    []string       `json:"conflicts,omitempty"`
	Handoff      Handoff        `json:"handoff"`
	Defect       string         `json:"defect,omitempty"`
	Replies      []FindingReply `json:"replies,omitempty"`
	GuardRefused []string       `json:"guard_refused,omitempty"`
	Rules        *Rules         `json:"rules,omitempty"`
}

// WHY: conflicts・guard_refused と意味が違い、エンジンだけが書くので返答の形には足さない
type Rules struct {
	Violation string `json:"violation,omitempty"`
	Skipped   string `json:"skipped,omitempty"`
}

type Handoff struct {
	Files       []string `json:"files"`
	CriteriaMet []string `json:"criteria_met"`
	Notes       string   `json:"notes,omitempty"`
}

// WHY: エージェントから受けるのはファイルと名だけ。コマンドを受けると、任意のコマンドが回る
type FindingReply struct {
	Finding  string `json:"finding"`
	Action   string `json:"action"`
	Evidence string `json:"evidence"`
	Guard    *Guard `json:"guard,omitempty"`
	Lint     *Lint  `json:"lint,omitempty"`
}

type Guard struct {
	File string `json:"file"`
	Name string `json:"name"`
}

// WHY: 規則は重ねるファイルが複数要るので、試験を1つだけ指す Guard では表せない
type Lint struct {
	Rule  string   `json:"rule"`
	Files []string `json:"files"`
}

type Check struct {
	Tree        string   `json:"tree"`
	Passed      bool     `json:"passed"`
	Failures    string   `json:"failures,omitempty"`
	Quarantined []string `json:"quarantined,omitempty"`
}

type Review struct {
	Findings []Finding `json:"findings"`
}

type Finding struct {
	ID       string `json:"id"`
	Severity string `json:"severity"`
	Location string `json:"location"`
	Evidence string `json:"evidence"`
	Text     string `json:"text"`
	// WHY: 並びにすると Finding を map のキーにできず、退けた指摘を突き合わせられないので1つにする
	Criterion string `json:"criterion,omitempty"`
}

func (f Finding) Names() bool { return strings.TrimSpace(f.Criterion) != "" }

// WHY: 元の深刻度で比べる所が残ると、条件を名指しした低が直す側にも画面にも出ないまま通らなくなる
func (f Finding) Weight() string {
	if f.Names() && f.Severity == "low" {
		return "medium"
	}
	return f.Severity
}

// WHY: PullBody はエージェントが PR の本文を書いた場所。PullBodyText は検査を通った本文で、公開の時に場所のファイルが残っているとは限らないので、エンジンが読んで記録に残す
type Accept struct {
	Criteria     []CriterionVerdict `json:"criteria"`
	PullBody     string             `json:"pull_body,omitempty"`
	PullBodyText string             `json:"pull_body_text,omitempty"`
}

type CriterionVerdict struct {
	ID       string `json:"id"`
	Verdict  string `json:"verdict"`
	Evidence string `json:"evidence,omitempty"`
}

type Publish struct {
	Number   int    `json:"number,omitempty"`
	State    string `json:"state,omitempty"`
	Head     string `json:"head"`
	MainHead string `json:"main_head"`
	Tree     string `json:"tree"`
	Refused  string `json:"refused,omitempty"`
}

type Retro struct {
	Metrics  string         `json:"metrics"`
	Review   string         `json:"review"`
	Requests []RetroRequest `json:"requests,omitempty"`
}

type RetroRequest struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

func Decode(text string) (*Step, bool) {
	if text == "" {
		return nil, false
	}
	var r Step
	if json.Unmarshal([]byte(text), &r) != nil {
		return nil, false
	}
	return &r, true
}
