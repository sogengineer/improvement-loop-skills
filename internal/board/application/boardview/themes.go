//declscope:core

package boardview

import (
	"slices"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/wording"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	stateMerged    = "merged"
	stateAbandoned = "abandoned"
	stateEscalated = "escalated"
	stateAsking    = "asking"
	stateAwaiting  = "awaiting_merge"
	stateReceived  = "received"
	statePaused    = "paused"
	stateRunning   = "running"
	stateScheduled = "rescheduled"
	stateWaiting   = "waiting"

	prClosed = "closed"
	prOpen   = "open"

	summaryLimit = 120

	quitTheme = "theme"
	quitMerge = "merge"
	quitNone  = "none"
)

// WHY: カード1枚の材料を1回の読みで集める。別々に読むと、列・道・見込みが食い違う
type theme struct {
	info        progress.Theme
	lane        string
	entries     []domain.Entry
	lanes       []domain.Lane
	published   bool
	publishedAt domain.Instant
	publish     *result.Publish
	// WHY: 同じ状態の公開の行は後にも積まれるので、状態が変わった行の時刻を持つ
	publishedAs domain.Instant
	design      *result.Design
	files       []string
}

func (s folded) themes() (current, past []Theme) {
	current, past = []Theme{}, []Theme{}
	var passed []order
	for n := 1; n <= s.round; n++ {
		for _, name := range s.p.Round(n).Themes() {
			of, _ := s.p.Theme(n, name)
			t := s.collect(of)
			if n < s.round && !s.kept(t) {
				if view := s.theme(t); view.State == stateMerged || view.State == stateAbandoned {
					past = append(past, view)
				}
				continue
			}
			view := s.theme(t)
			if view.State == stateAwaiting {
				passed = append(passed, mergeWait(t, view.PRs))
			}
			current = append(current, view)
		}
	}
	mergeOrder(current, passed)
	return current, past
}

func (s folded) kept(t theme) bool {
	open := slices.ContainsFunc(s.p.Following(), func(f progress.Theme) bool { return f.Lane() == t.lane })
	return open || len(s.turnsIn(t.lane)) > 0
}

func (s folded) collect(info progress.Theme) theme {
	t := theme{info: info, lane: info.Lane(), published: info.Passed(domain.StepPublish)}
	for _, l := range s.all {
		if domain.ThemeOf(l.Name()) == t.lane {
			t.lanes = append(t.lanes, l)
		}
	}
	for _, e := range s.snap.Entries {
		if domain.ThemeOf(e.Lane()) != t.lane {
			continue
		}
		t.entries = append(t.entries, e)
		if e.Kind() == domain.RunEnded && e.Reason() == domain.ReplyRecorded {
			t.take(e)
		}
	}
	return t
}

func (t *theme) take(e domain.Entry) {
	r, ok := result.Decode(e.StepResult())
	if !ok {
		return
	}
	switch {
	case r.Design != nil && e.Decision() == domain.GatePass:
		t.design = r.Design
	case r.Implement != nil:
		t.files = append(t.files, r.Implement.Files...)
	case r.Publish != nil && r.Publish.State != "":
		if r.Publish.State != t.prState() {
			t.publishedAs = e.At()
		}
		t.publish = r.Publish
	}
	if e.Run().Step() == domain.StepPublish && e.Decision() == domain.GatePass && !domain.ThemeMainLane(e.Lane()) {
		t.publishedAt = e.At()
	}
}

func (t theme) prState() string {
	if t.publish == nil {
		return ""
	}
	return t.publish.State
}

func (t theme) has(match func(domain.Lane) bool) bool {
	return slices.ContainsFunc(t.lanes, match)
}

func (t theme) in(state domain.LaneState) bool {
	return t.has(func(l domain.Lane) bool { return l.State() == state })
}

// WHY: ランナーが止まっている間も真にすると、片付かないレーンのせいでいつまでもマージできない
func (s folded) pulling(t theme) bool {
	return s.snap.Held && t.has(func(l domain.Lane) bool { return domain.ThemeMainLane(l.Name()) && !l.Settled() })
}

func (t Theme) AwaitsMerge() bool { return t.State == stateAwaiting }

// WHY: 上から順に当てる。並べ替えると、終わったテーマが番や実行中に見える
func (s folded) themeState(t theme, received *Received) string {
	switch {
	case t.prState() == stateMerged:
		return stateMerged
	case t.prState() == prClosed || (!t.published && (t.info.Closed() || s.rec.ThemeClosed(t.lane))):
		return stateAbandoned
	case t.in(domain.Escalated):
		return stateEscalated
	case t.in(domain.AwaitingAnswer):
		return stateAsking
	case t.published:
		return stateAwaiting
	case received != nil:
		return stateReceived
	}
	return s.liveState(t)
}

func (s folded) liveState(t theme) string {
	switch {
	case s.runner.CanResume:
		return statePaused
	case t.has(domain.Lane.Open):
		return stateRunning
	case t.in(domain.UpForReschedule):
		return stateScheduled
	}
	return stateWaiting
}

// WHY: 列・道・見込みはこの1つの値から作る。別の所で決め直すと食い違う
func (s folded) currentStep(t theme, stations []station, state string) domain.StepID {
	if n := len(stations); state == stateAbandoned && n > 0 {
		return stations[n-1].step
	}
	if t.published || slices.ContainsFunc(s.turnsIn(t.lane), func(u Turn) bool { return domain.ThemeMainLane(u.Lane) }) {
		return domain.StepPublish
	}
	var found []domain.StepID
	for _, v := range s.survey {
		if domain.ThemeOf(v.Lane()) != t.lane || domain.ThemeMainLane(v.Lane()) || v.State() == step.StateClosed || v.State() == step.StateBlocked {
			continue
		}
		id := s.rec.Lane(v.Lane()).Run().Step()
		if v.State() == step.StateReady {
			id = v.Start().Run().Step()
		}
		found = append(found, id)
	}
	for _, id := range domain.StepIDs() {
		if pathInTheme(id) && slices.Contains(found, id) {
			return id
		}
	}
	if n := len(stations); n > 0 {
		return stations[n-1].step
	}
	return domain.StepDesign
}

func (s folded) theme(t theme) Theme {
	received := t.received(s.rec)
	state := s.themeState(t, received)
	stations := pathStations(t.entries)
	current := s.currentStep(t, stations, state)
	view := Theme{Lane: t.lane, Title: wording.Clean(t.info.Name(), s.snap.Language), Step: string(current), State: state, Lap: 1,
		Turns: s.turnsIn(t.lane), Received: received, PRs: s.prs(t),
		Human: t.info.Human(), Summary: s.summary(t), Started: len(stations) > 0, Slices: slicesOf(t.info), Pulling: s.pulling(t),
		Steers: t.info.Steers() - t.info.Heard()}
	if state == stateScheduled {
		view.WakeAt = millis(firstWake(t.lanes))
	}
	_, view.Forecast, view.Lap, view.Since = s.path(t, stations, current, state)
	switch state {
	case stateMerged:
		view.Steers, view.EndedAt = 0, millis(t.publishedAs)
	case stateAbandoned:
		why, at := t.abandoned(s.snap.Language)
		view.Steers, view.AbandonedWhy, view.EndedAt = 0, &why, millis(at)
	}
	return view
}

func (s folded) summary(t theme) *string {
	requests := engine.Adopted(s.snap.Entries, t.info.Round(), t.info.Name())
	if len(requests) == 0 || strings.TrimSpace(requests[0].Why) == "" {
		return nil
	}
	// WHY: 画面の言語で比べると、記録の「Untitled」が英語でだけ概要から消える
	text := wording.Clean(requests[0].Why, message.Japanese)
	if text == wording.Untitled.In(message.Japanese) {
		return nil
	}
	if chars := []rune(text); len(chars) > summaryLimit {
		text = string(chars[:summaryLimit-1]) + "…"
	}
	return &text
}

func slicesOf(info progress.Theme) *Slices {
	list := info.Slices()
	if len(list) == 0 {
		return nil
	}
	out := &Slices{Total: len(list)}
	for _, sl := range list {
		if info.SliceDone(sl.ID()) {
			out.Done++
		}
	}
	return out
}

// WHY: ランナーが次の実行を出すまでは、答えも指示も読まれていない
func (t theme) received(rec domain.Record) *Received {
	waiting := map[string]Received{}
	for _, e := range t.entries {
		switch {
		case e.Kind() == domain.Issued:
			delete(waiting, e.Lane())
		case e.Kind() == domain.Answered && e.Answer() != "":
			waiting[e.Lane()] = Received{Kind: "answer", At: int64(e.At())}
		case e.Kind() == domain.InstructionKind && e.Instruction() == domain.Retry:
			waiting[e.Lane()] = Received{Kind: "retry", At: int64(e.At())}
		}
	}
	var last *Received
	for lane, r := range waiting {
		if rec.Lane(lane).State() == domain.Pending && (last == nil || r.At > last.At) {
			last = &Received{Kind: r.Kind, At: r.At}
		}
	}
	return last
}

func (s folded) turnsIn(themeLane string) []Turn {
	return s.turnsOn(func(lane string) bool { return domain.ThemeOf(lane) == themeLane })
}

func (s folded) turnsOn(match func(lane string) bool) []Turn {
	out := []Turn{}
	for _, t := range s.turns {
		if match(t.Lane) {
			out = append(out, s.turn(t.Lane, t.Question))
		}
	}
	slices.SortStableFunc(out, func(a, b Turn) int { return int(a.At - b.At) })
	return out
}

func (s folded) turn(lane string, question bool) Turn {
	last := domain.NewBootedEntry(0, false)
	for _, e := range s.snap.Entries {
		if e.Lane() != lane {
			continue
		}
		if e.Kind() == domain.EscalatedKind || e.Kind() == domain.RunEnded && (e.Outcome() == domain.Asked || e.Occupied()) {
			last = e
		}
	}
	quit := quitTheme
	switch {
	case domain.ThemeMainLane(lane):
		quit = quitMerge
	case domain.ThemeOf(lane) == "":
		quit = quitNone
	}
	out := Turn{Lane: lane, At: int64(last.At())}
	if question {
		out.Kind, out.Question = "question", questionOf(last, quit, s.snap.Language)
		return out
	}
	out.Kind, out.Escalation = "escalation", s.escalation(lane, quit, last.Note())
	return out
}

func questionOf(e domain.Entry, quit string, l message.Language) *Question {
	r, ok := result.Decode(e.StepResult())
	if !ok || len(r.Questions) == 0 || len(r.Questions[0].Choices) == 0 {
		return &Question{Title: wording.UntitledQuestion.In(l), Choices: []Choice{}, Quit: quit}
	}
	q := r.Questions[0]
	out := &Question{ID: q.ID, Title: q.Title, Premise: q.Premise, Recommended: q.Recommended, Why: q.Why, Quit: quit}
	for _, c := range q.Choices {
		out.Choices = append(out.Choices, Choice{ID: c.ID, Name: c.Label, Effect: c.Effect})
	}
	return out
}

func (s folded) escalation(lane, quit, note string) *Escalation {
	l := s.rec.Lane(lane)
	of, _ := s.p.Theme(l.Round(), l.Theme())
	ready := slices.ContainsFunc(s.collect(of).entries, func(e domain.Entry) bool {
		r, ok := result.Decode(e.StepResult())
		return ok && r.Publish != nil && r.Publish.State == prOpen
	})
	stuck := wording.NewStuck(l.Cause(), l.Run().Step(), l.LastEnd(), l.Tries(), ready).WithNote(note)
	said := s.snap.Language
	return &Escalation{Title: stuck.Title(said), What: stuck.What(said), Retry: stuck.Retry(said), Tries: l.Tries(), Quit: quit}
}
