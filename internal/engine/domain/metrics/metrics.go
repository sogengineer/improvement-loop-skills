//declscope:core

package metrics

import (
	"sort"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type Figures struct {
	adopted        int
	untouched      int
	answeredToPR   int
	toPR           []domain.Span
	asks           int
	answerWait     domain.Span
	restarts       int
	reschedules    int
	runTime        domain.Span
	rescheduleWait domain.Span
	escalationWait domain.Span
	checkTime      domain.Span
	heavyCheckTime domain.Span
	tokens         map[string]int64
	prs            int
	gaps           int
	answers        int
	instructions   int
	takeIns        int
	conflicts      int
	flakySuspects  int
	unmeasured     map[domain.StepID]int
}

func (f Figures) Adopted() int   { return f.adopted }
func (f Figures) Untouched() int { return f.untouched }

func (f Figures) AnsweredToPR() int { return f.answeredToPR }
func (f Figures) Asks() int         { return f.asks }
func (f Figures) Restarts() int     { return f.restarts }
func (f Figures) Reschedules() int  { return f.reschedules }

func (f Figures) MedianToPR() domain.Span     { return median(f.toPR) }
func (f Figures) RunTime() domain.Span        { return f.runTime }
func (f Figures) AnswerWait() domain.Span     { return f.answerWait }
func (f Figures) RescheduleWait() domain.Span { return f.rescheduleWait }
func (f Figures) EscalationWait() domain.Span { return f.escalationWait }
func (f Figures) CheckTime() domain.Span      { return f.checkTime }
func (f Figures) HeavyCheckTime() domain.Span { return f.heavyCheckTime }
func (f Figures) PRs() int                    { return f.prs }
func (f Figures) Gaps() int                   { return f.gaps }
func (f Figures) Answers() int                { return f.answers }
func (f Figures) Instructions() int           { return f.instructions }
func (f Figures) TakeIns() int                { return f.takeIns }
func (f Figures) ConflictTakeIns() int        { return f.conflicts }
func (f Figures) FlakySuspects() int          { return f.flakySuspects }
func (f Figures) Tokens(model string) int64   { return f.tokens[model] }

func (f Figures) Models() []string {
	out := make([]string, 0, len(f.tokens))
	for m := range f.tokens {
		out = append(out, m)
	}
	sort.Strings(out)
	return out
}

func (f Figures) Unmeasured(id domain.StepID) int { return f.unmeasured[id] }

func (f Figures) UnmeasuredSteps() []domain.StepID {
	out := make([]domain.StepID, 0, len(f.unmeasured))
	for id := range f.unmeasured {
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

type theme struct {
	started   domain.Instant
	pr        bool
	asked     bool
	escalated bool
}

// WHY: PR の後の問いや指示まで数えると、人が触らずに PR まで行った割合が下がる
func (t *theme) touch(escalated bool) {
	switch {
	case t.pr:
	case escalated:
		t.escalated = true
	default:
		t.asked = true
	}
}

// WHY: 待ち始めを1つの欄にまとめると種類の違う待ちが上書きされるので、種類ごとに持つ
type wait int

const (
	waitAnswer wait = iota
	waitReschedule
	waitEscalation
)

type counter struct {
	f       Figures
	themes  map[string]*theme
	issued  map[string]domain.Instant
	waiting map[wait]map[string]domain.Instant
	failed  map[checkedTree]bool
}

type checkedTree struct{ check, tree string }

func Count(entries []domain.Entry, p progress.Progress, round int) Figures {
	c := counter{f: Figures{tokens: map[string]int64{}, unmeasured: map[domain.StepID]int{}}, themes: map[string]*theme{}, issued: map[string]domain.Instant{}, failed: map[checkedTree]bool{},
		waiting: map[wait]map[string]domain.Instant{waitAnswer: {}, waitReschedule: {}, waitEscalation: {}}}
	for _, name := range p.Round(round).Themes() {
		c.themes[progress.ThemeLane(round, name)] = &theme{}
	}
	c.f.adopted = len(c.themes)
	prefix := progress.RoundLane(round)
	// WHY: 時間は行の時刻の順に数える（並び順で時間が変わらない）。同じ時刻の行は書いた順
	entries = append([]domain.Entry(nil), entries...)
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].At() < entries[j].At() })
	for _, e := range entries {
		if e.Lane() == prefix || strings.HasPrefix(e.Lane(), prefix+"/") {
			c.add(e)
		}
	}
	for _, t := range c.themes {
		switch {
		case !t.pr:
		case !t.asked && !t.escalated:
			c.f.untouched++
		case !t.escalated:
			c.f.answeredToPR++
		}
	}
	return c.f
}

func (c *counter) themeOf(lane string) *theme {
	if t, ok := c.themes[domain.ThemeOf(lane)]; ok {
		return t
	}
	return &theme{}
}

func (c *counter) add(e domain.Entry) {
	t := c.themeOf(e.Lane())
	switch e.Kind() {
	case domain.Issued:
		c.issued[e.Lane()] = e.At()
		c.f.rescheduleWait += c.since(waitReschedule, e)
		c.f.escalationWait += c.since(waitEscalation, e)
	case domain.RunEnded:
		c.ended(e, t)
	case domain.CheckRan:
		c.f.checkTime += e.Took()
		if e.FullRunReason() != "" {
			c.f.heavyCheckTime += e.Took()
		}
		// WHY: 前の合格の使い回しは回していないので時間が0。数えると、落ちたままの検査が通ったように見える
		if e.Passed() && e.Took() == 0 {
			return
		}
		at := checkedTree{check: e.Check(), tree: e.Tree()}
		if e.Passed() && c.failed[at] {
			c.f.flakySuspects++
		}
		c.failed[at] = !e.Passed()
	case domain.Answered:
		if e.Answer() == "" {
			return
		}
		c.f.answers++
		t.touch(false)
		c.f.answerWait += c.since(waitAnswer, e)
	case domain.EscalatedKind:
		t.touch(true)
		c.f.rescheduleWait += c.since(waitReschedule, e)
		c.start(waitEscalation, e)
	case domain.InstructionKind:
		c.f.instructions++
		t.touch(true)
		c.f.escalationWait += c.since(waitEscalation, e)
		c.f.answerWait += c.since(waitAnswer, e)
	case domain.Woke:
		c.f.rescheduleWait += c.since(waitReschedule, e)
	}
}

func (c *counter) start(k wait, e domain.Entry) {
	c.waiting[k][e.Lane()] = e.At()
}

func (c *counter) since(k wait, e domain.Entry) domain.Span {
	at, ok := c.waiting[k][e.Lane()]
	if !ok {
		return 0
	}
	delete(c.waiting[k], e.Lane())
	return domain.Span(e.At() - at)
}

func (c *counter) ended(e domain.Entry, t *theme) {
	if at, ok := c.issued[e.Lane()]; ok {
		c.f.runTime += domain.Span(e.At() - at)
		delete(c.issued, e.Lane())
	}
	u := e.Usage()
	c.f.tokens[e.Model()] += u.Input() + u.Output() + u.Cache()
	// WHY: 取れない訳があっても量は分からないので、欠けに数えないとトークンの数字を信じすぎる
	if u.Missing() != "" || u == (domain.Usage{}) {
		c.f.gaps++
		if u.Missing() != domain.EngineStepUsage && u.Missing() != domain.NotStartedUsage {
			c.f.unmeasured[e.Run().Step()]++
		}
	}
	for _, adopted := range c.themes {
		if e.Run().Step() == domain.StepIntake && e.Decision() == domain.GatePass {
			adopted.started = e.At()
		}
	}
	switch e.Outcome() {
	case domain.Deferred:
		c.f.reschedules++
		c.start(waitReschedule, e)
	case domain.Asked:
		c.f.asks++
		t.touch(false)
		c.start(waitAnswer, e)
	case domain.Reaped:
		if e.Reason() != domain.ReplyRecorded {
			c.f.restarts++
		}
	}
	if e.Run().Step() != domain.StepPublish || e.Reason() != domain.ReplyRecorded {
		return
	}
	c.f.takeIns++
	if e.Decision() == domain.GateBack {
		c.f.conflicts++
	}
	if e.Decision() == domain.GatePass && !t.pr {
		c.f.prs++
		t.pr = true
		c.f.toPR = append(c.f.toPR, domain.Span(e.At()-t.started))
	}
}

func median(spans []domain.Span) domain.Span {
	if len(spans) == 0 {
		return 0
	}
	s := append([]domain.Span(nil), spans...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	mid := len(s) / 2
	if len(s)%2 == 1 {
		return s[mid]
	}
	return (s[mid-1] + s[mid]) / 2
}
