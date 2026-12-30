package domain

import "github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"

const (
	limitTries          = 3
	limitTotal          = 100
	limitReschedule     = 6
	limitLease          = 20 * Minute
	limitWait           = 30 * Minute
	limitRescheduleTime = 6 * Hour
	limitSameDenial     = 2
	limitRunTime        = 10 * Hour
	limitTokens         = 150_000_000
)

type Limits struct {
	steps          map[StepID]limitStep
	tries          int
	total          int
	reschedule     int
	lease          Span
	wait           Span
	rescheduleTime Span
	runTime        Span
	tokens         int64
	restarts       Density
	escalations    Density
	language       message.Language
}

type limitStep struct {
	tries int
	lease Span
}

func NewLimits(tries, total, reschedule int, lease, wait Span) Limits {
	return Limits{steps: map[StepID]limitStep{}, tries: tries, total: total, reschedule: reschedule, lease: lease, wait: wait,
		rescheduleTime: limitRescheduleTime, runTime: limitRunTime, tokens: limitTokens,
		restarts: DefaultDensity(), escalations: DefaultDensity()}.WithLanguage(message.Japanese)
}

// WHY: 記録の note は後から訳し直せないので、書くときのループの言語をここで持つ
func (m Limits) WithLanguage(l message.Language) Limits {
	m.language = l
	return m
}

func DefaultLimits() Limits {
	return NewLimits(limitTries, limitTotal, limitReschedule, limitLease, limitWait)
}

func (m Limits) WithStep(id StepID, tries int, lease Span) Limits {
	steps := make(map[StepID]limitStep, len(m.steps)+1)
	for k, v := range m.steps {
		steps[k] = v
	}
	steps[id] = limitStep{tries: tries, lease: lease}
	m.steps = steps
	return m
}

func (m Limits) WithLease(lease Span) Limits {
	if lease <= 0 {
		return m
	}
	m.lease = lease
	for id, s := range m.steps {
		m = m.WithStep(id, s.tries, lease)
	}
	return m
}

func (m Limits) WithThemeTries(total int) Limits {
	if total > 0 {
		m.total = total
	}
	return m
}

func (m Limits) ThemeTries() int {
	return m.total
}

func (m Limits) StepTries(id StepID) int {
	if s, ok := m.steps[id]; ok && s.tries > 0 {
		return s.tries
	}
	return m.tries
}

func (m Limits) StepLease(id StepID) Span {
	if s, ok := m.steps[id]; ok && s.lease > 0 {
		return s.lease
	}
	return m.lease
}

func (m Limits) WithTotals(rescheduleTime, runTime Span, tokens int64) Limits {
	m.rescheduleTime, m.runTime, m.tokens = rescheduleTime, runTime, tokens
	return m
}

func (m Limits) WithDensity(restarts, escalations Density) Limits {
	m.restarts, m.escalations = restarts, escalations
	return m
}

func RescheduleTimeLimit() Span {
	return limitRescheduleTime
}

// WHY: ランナーの引数の既定を 0 にすると、引数なしで起こしたときテーマ全体の上限が効かない
func ThemeRunTimeLimit() Span { return limitRunTime }

func ThemeTokenLimit() int64 { return limitTokens }

func (m Limits) Restarts() Density    { return m.restarts }
func (m Limits) Escalations() Density { return m.escalations }

func (m Limits) Reached(l Lane, step StepID) (EscalationCause, bool) {
	switch {
	case l.SameDenial() >= limitSameDenial:
		return RepeatedDenial, true
	case l.TriesAt(step) >= m.laneTries(l.Name(), step) || l.Total() >= m.total:
		return LimitReached, true
	case m.runTime > 0 && l.RanFor() >= m.runTime:
		return RunTimeLimit, true
	case m.tokens > 0 && l.Tokens() >= m.tokens:
		return TokenLimit, true
	}
	return "", false
}

func (m Limits) ReachedIn(r Record, lane string, step StepID) (EscalationCause, bool) {
	if cause, hit := m.reachedLane(r.Lane(lane), step); hit {
		return cause, true
	}
	return m.ThemeReached(r, lane)
}

// WHY: 「戻す」の後は、次に起こすステップと上限に着いたステップが違うので、全ステップの数えを見る
func (m Limits) reachedLane(l Lane, step StepID) (EscalationCause, bool) {
	cause, hit := m.Reached(l, step)
	for _, s := range StepIDs() {
		if !hit && l.TriesAt(s) >= m.laneTries(l.Name(), s) {
			cause, hit = LimitReached, true
		}
	}
	return cause, hit
}

func (m Limits) ThemeReached(r Record, lane string) (EscalationCause, bool) {
	u := r.ThemeUse(lane)
	switch {
	case u.Tries() >= m.total:
		return LimitReached, true
	case m.runTime > 0 && u.RanFor() >= m.runTime:
		return RunTimeLimit, true
	case m.tokens > 0 && u.Tokens() >= m.tokens:
		return TokenLimit, true
	}
	return "", false
}

// WHY: 訳（cause）はステップの上限と同じなので、この note が無いとテーマ全体の上限を見分けられない
const ThemeLimitNote = "テーマ全体の上限（テーマのレーンと下のレーンの合計の試行・実行中の時間・トークン）に当たった。「もう一度」で合計を0に戻すか、「やめる」で閉じる"

const themeLimitNoteEnglish = "The theme-wide limit was reached (tries, running time or tokens, summed over the theme lane and the lanes under it). " +
	"Retry to reset the totals to 0, or abandon to close the theme."

func (m Limits) LimitEscalation(stamp Stamp, r Record, lane string, step StepID) (Entry, bool) {
	l := r.Lane(lane)
	cause, hit := m.ReachedIn(r, lane, step)
	if !hit {
		return Entry{}, false
	}
	e := NewEscalatedEntry(stamp, cause, l.LastEnd(), 0).WithNote(l.LastNote())
	if _, own := m.reachedLane(l, step); !own {
		note := ThemeLimitNote
		if m.language == message.English {
			note = themeLimitNoteEnglish
		}
		e = e.WithNote(note)
	}
	return e, true
}

func (m Limits) laneTries(lane string, step StepID) int {
	if step == StepImplement && ThemeMainLane(lane) {
		return ThemeMainImplementTries
	}
	return m.StepTries(step)
}

func (m Limits) RescheduleExceeded(l Lane) bool {
	return l.Rescheduled() > m.reschedule || (m.rescheduleTime > 0 && l.Waited() > m.rescheduleTime)
}

func (m Limits) LeaseUntil(now Instant, step StepID) Instant {
	return now.Add(m.StepLease(step))
}

func (m Limits) Wait() Span {
	return m.wait
}

// WHY: エンジンを読めない・次を聞けないのが続いたら、ループ全体のエスカレーションにする長さ。表に行の無いステップのリースと同じにし、子をリースで止めるより長く誰にも知らせないことを無くす
func (m Limits) EngineSilence() Span {
	return m.lease
}
