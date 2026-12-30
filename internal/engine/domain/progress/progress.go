//declscope:core

package progress

import (
	"maps"
	"strconv"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func RoundLane(round int) string { return "r" + strconv.Itoa(round) }

func ThemeLane(round int, theme string) string { return RoundLane(round) + "/" + theme }

func SliceLane(round int, theme, slice string) string { return ThemeLane(round, theme) + "/" + slice }

// WHY: 戻すも試行に数えないと、戻る道が止まらない
type Lane struct {
	name     string
	attempts map[domain.StepID]int
	asking   bool
	asked    domain.StepID
	answers  map[domain.StepID]bool
	closed   bool
	running  bool
}

func (l Lane) Name() string                    { return l.name }
func (l Lane) Attempts(step domain.StepID) int { return l.attempts[step] }
func (l Lane) Asking() bool                    { return l.asking }
func (l Lane) Closed() bool                    { return l.closed }
func (l Lane) Running() bool                   { return l.running }

// WHY: ほかのステップの進みで答えを外すと、問うたステップの次の依頼文に答えが入らない
func (l Lane) AnswerFor(step domain.StepID) bool { return l.answers[step] }

type Round struct {
	number int
	intake bool
	themes []string
	closed bool
}

func (r Round) Number() int      { return r.number }
func (r Round) Intake() bool     { return r.intake }
func (r Round) Themes() []string { return append([]string(nil), r.themes...) }
func (r Round) Closed() bool     { return r.closed }

// WHY: 実装の行は木のハッシュを持たないので、検査に入るかは version と checked で決める
type Theme struct {
	round       int
	name        string
	human       bool
	branch      string
	designed    bool
	slices      []Slice
	criteria    []string
	done        map[string]bool
	used        map[string]bool
	fix         domain.StepID
	passed      map[domain.StepID]bool
	defects     int
	reviewBacks int
	version     int
	checked     int
	everChecked bool
	checkedTree string
	closed      bool
	prOpen      bool
	undrafted   bool
	mainHead    string
	merges      []*Merge
	steers      int
	taken       int
	heard       int
}

func (t Theme) Round() int                     { return t.round }
func (t Theme) Name() string                   { return t.name }
func (t Theme) Lane() string                   { return ThemeLane(t.round, t.name) }
func (t Theme) Human() bool                    { return t.human }
func (t Theme) Branch() string                 { return t.branch }
func (t Theme) Designed() bool                 { return t.designed }
func (t Theme) Slices() []Slice                { return append([]Slice(nil), t.slices...) }
func (t Theme) SliceDone(id string) bool       { return t.done[id] }
func (t Theme) Fix() domain.StepID             { return t.fix }
func (t Theme) Passed(step domain.StepID) bool { return t.passed[step] }
func (t Theme) Defects() int                   { return t.defects }
func (t Theme) ReviewBacks() int               { return t.reviewBacks }
func (t Theme) TreeChanged() bool              { return t.version > t.checked }
func (t Theme) Checked() bool                  { return t.everChecked }
func (t Theme) CheckedTree() string            { return t.checkedTree }
func (t Theme) Undrafted() bool                { return t.undrafted }
func (t Theme) Closed() bool                   { return t.closed }
func (t Theme) Steers() int                    { return t.steers }
func (t Theme) Heard() int                     { return t.heard }
func (t Theme) Steered() bool                  { return t.heard < t.steers }

const SteerPrefix = "steer-"

func SteerID(n int) string { return SteerPrefix + strconv.Itoa(n) }

// WHY: 取り込んだ指定を条件に足さないと、受け入れが確かめないまま PR になる
func (t Theme) Criteria() []string {
	out := append([]string(nil), t.criteria...)
	for n := 1; n <= t.heard; n++ {
		out = append(out, SteerID(n))
	}
	return out
}

// WHY: 閉じたレーンは開け直せないので、設計をやり直しても前に取り込んだスライスの id は使わせない
func (t Theme) SliceUsed(id string) bool { return t.used[id] }

func (t Theme) SliceFiles(id string) ([]string, bool) {
	for _, s := range t.slices {
		if s.ID() == id {
			return s.Files(), true
		}
	}
	return nil, false
}

type Progress struct {
	main   string
	pulled map[string]string
	upto   int
	rounds int
	round  map[int]*Round
	themes map[string]*Theme
	lanes  map[string]*Lane
}

func (p Progress) Rounds() int { return p.rounds }

// WHY: main の先頭は記録に無く git にあるので、入れ忘れるとマージ後の取り込みが起きない
func (p Progress) WithMain(head string) Progress {
	p.main = head
	return p
}

func (p Progress) Main() string { return p.main }

// WHY: PR の状態は記録に無く GitHub にあるので、入れないと片付いた PR を開いたまま追う
func (p Progress) WithPulled(states map[string]string) Progress {
	p.pulled = maps.Clone(states)
	return p
}

func (p Progress) Pulled(themeLane string) string { return p.pulled[themeLane] }

// WHY: 始めていないループは周が0で、この確かめが無いと全周が閉じた扱いになる
func (p Progress) Settled() bool {
	if p.rounds == 0 {
		return false
	}
	for i := 1; i <= p.rounds; i++ {
		if !p.Round(i).Closed() {
			return false
		}
	}
	return true
}

// WHY: ランナーはこれが空になるまで残って取り込むので、開いた PR を落とすと追わなくなる
func (p Progress) Following() []Theme {
	var out []Theme
	for n := 1; n <= p.rounds; n++ {
		for _, name := range p.Round(n).Themes() {
			if t, ok := p.Theme(n, name); ok && t.closed && t.prOpen {
				out = append(out, t)
			}
		}
	}
	return out
}

func (p Progress) Round(n int) Round {
	if r, ok := p.round[n]; ok {
		return r.copied()
	}
	return Round{number: n}
}

func (p Progress) Theme(round int, name string) (Theme, bool) {
	return p.ThemeAt(ThemeLane(round, name))
}

func (p Progress) ThemeAt(lane string) (Theme, bool) {
	t, ok := p.themes[lane]
	if !ok {
		return Theme{}, false
	}
	return t.copied(), true
}

// WHY: 前の周の取り込みの実行に、同じ名の後の周のテーマを当てないよう upto で区切る
func (p Progress) LatestTheme(name string) (Theme, bool) {
	best := 0
	for n := range p.round {
		if _, ok := p.themes[ThemeLane(n, name)]; ok && n > best && (p.upto == 0 || n <= p.upto) {
			best = n
		}
	}
	return p.Theme(best, name)
}

func (p Progress) Upto(round int) Progress {
	p.upto = round
	return p
}

func (p Progress) Lane(name string) Lane {
	if l, ok := p.lanes[name]; ok {
		return l.copied()
	}
	return Lane{name: name}
}

func (r *Round) copied() Round {
	out := *r
	out.themes = r.Themes()
	return out
}

func (t *Theme) copied() Theme {
	out := *t
	out.slices = t.Slices()
	out.criteria = append([]string(nil), t.criteria...)
	out.done = maps.Clone(t.done)
	out.used = maps.Clone(t.used)
	out.passed = maps.Clone(t.passed)
	out.merges = make([]*Merge, len(t.merges))
	for i, m := range t.merges {
		c := *m
		out.merges[i] = &c
	}
	return out
}

func (l *Lane) copied() Lane {
	out := *l
	out.attempts = maps.Clone(l.attempts)
	out.answers = maps.Clone(l.answers)
	return out
}
