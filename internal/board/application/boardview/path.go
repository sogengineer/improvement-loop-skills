//declscope:core

package boardview

import (
	"slices"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	pointDone  = "done"
	pointHere  = "here"
	pointAhead = "ahead"

	minSamples = 3
)

type station struct {
	step       domain.StepID
	lap        int
	start, end domain.Instant
	runs       []pathRun
}

// WHY: 終わっていない実行の ended は空の行で、時刻も通過判定の値も無い
type pathRun struct{ issued, ended domain.Entry }

func pathOrder(id domain.StepID) int { return slices.Index(domain.StepIDs(), id) }

// WHY: 周のステップがテーマの道に混じると、この先の並びが作れない
func pathInTheme(id domain.StepID) bool {
	return pathOrder(id) >= pathOrder(domain.StepDesign) && pathOrder(id) <= pathOrder(domain.StepPublish)
}

// WHY: main の取り込みは PR の後の仕事なので、道に混ぜると同じステップが戻って見える
func pathRuns(entries []domain.Entry) (issued []domain.Entry, ends map[string]domain.Entry) {
	ends = map[string]domain.Entry{}
	for _, e := range entries {
		switch {
		case domain.ThemeMainLane(e.Lane()):
		case e.Kind() == domain.Issued && pathInTheme(e.Run().Step()):
			issued = append(issued, e)
		case e.Kind() == domain.RunEnded:
			ends[pathKey(e)] = e
		}
	}
	slices.SortStableFunc(issued, func(a, b domain.Entry) int { return int(a.At() - b.At()) })
	return issued, ends
}

func pathKey(e domain.Entry) string { return e.Lane() + "#" + itoa(e.Token()) }

func pathStations(entries []domain.Entry) []station {
	issued, ends := pathRuns(entries)
	var out []station
	lap := 1
	for _, e := range issued {
		id, u := e.Run().Step(), pathRun{issued: e, ended: ends[pathKey(e)]}
		if n := len(out); n > 0 && out[n-1].step == id {
			out[n-1].end = max(out[n-1].end, u.ended.At())
			out[n-1].runs = append(out[n-1].runs, u)
			continue
		} else if n > 0 && pathOrder(id) < pathOrder(out[n-1].step) {
			lap++
		}
		out = append(out, station{step: id, lap: lap, start: e.At(), end: u.ended.At(), runs: []pathRun{u}})
	}
	return out
}

func pathMinutes(d domain.Span) int { return max(1, int((d+domain.Minute/2)/domain.Minute)) }

func pathMedians(entries []domain.Entry) map[domain.StepID]int {
	issued := map[string]domain.Instant{}
	spans := map[domain.StepID][]domain.Span{}
	for _, e := range entries {
		switch {
		case domain.ThemeMainLane(e.Lane()):
		case e.Kind() == domain.Issued:
			issued[pathKey(e)] = e.At()
		case e.Kind() == domain.RunEnded && e.Outcome() == domain.Progressed:
			if at, ok := issued[pathKey(e)]; ok {
				spans[e.Run().Step()] = append(spans[e.Run().Step()], e.At().Since(at))
			}
		}
	}
	out := map[domain.StepID]int{}
	for id, list := range spans {
		if len(list) < minSamples {
			continue
		}
		slices.Sort(list)
		mid := len(list) / 2
		median := list[mid]
		if len(list)%2 == 0 {
			median = (list[mid-1] + list[mid]) / 2
		}
		out[id] = pathMinutes(median)
	}
	return out
}

// WHY: 並列スライスは同時に進むので、実装は残りの本数でなく一番長い先行の並びで掛ける
func pathChain(t theme) int {
	depth := map[string]int{}
	list := t.info.Slices()
	longest := 1
	for range list {
		for _, sl := range list {
			if t.info.SliceDone(sl.ID()) {
				continue
			}
			n := 1
			for _, need := range sl.Needs() {
				n = max(n, depth[need]+1)
			}
			depth[sl.ID()] = n
			longest = max(longest, n)
		}
	}
	return min(longest, max(1, len(list)))
}

type ahead struct {
	step    domain.StepID
	minutes *int
}

func (s folded) ahead(t theme, current domain.StepID) []ahead {
	ids := domain.StepIDs()[pathOrder(current) : pathOrder(domain.StepPublish)+1]
	out := make([]ahead, 0, len(ids))
	for _, id := range ids {
		a := ahead{step: id}
		if m, ok := s.minutes[id]; ok {
			if id == domain.StepImplement {
				m *= pathChain(t)
			}
			a.minutes = &m
		}
		out = append(out, a)
	}
	return out
}

// WHY: 時刻が決まるのは実行中と再スケジュールだけ。ほかは始まりが分からないので分で返す
func (s folded) forecast(t theme, state string, since domain.Instant, list []ahead) (*Forecast, []*int64) {
	starts := make([]*int64, len(list))
	total := 0
	for _, a := range list {
		if a.minutes == nil {
			return nil, starts
		}
		total += *a.minutes
	}
	var at domain.Instant
	// WHY: ランナーが落ちた後の「実行中」に時刻を出すと、止まったループの View が今の時刻で変わり、使い回せない
	switch {
	case state == stateRunning && s.snap.Held:
		left := domain.Span(*list[0].minutes)*domain.Minute - s.now.Since(since)
		at = s.now.Add(max(left, domain.Minute))
	case state == stateScheduled:
		at = firstWake(t.lanes).Add(domain.Span(*list[0].minutes) * domain.Minute)
	default:
		return &Forecast{Minutes: &total}, starts
	}
	for i := 1; i < len(list); i++ {
		starts[i] = millis(at)
		at = at.Add(domain.Span(*list[i].minutes) * domain.Minute)
	}
	return &Forecast{At: millis(at)}, starts
}

func (s folded) path(t theme, stations []station, current domain.StepID, state string) ([]Station, *Forecast, int, int64) {
	if t.published {
		lap := 1
		if n := len(stations); n > 0 {
			lap = stations[n-1].lap
		}
		return pathDone(stations), nil, lap, int64(t.publishedAt)
	}
	done, here := stations, station{step: current, lap: 1, start: s.adoptedAt(t.info.Round())}
	if n := len(stations); n > 0 {
		last := stations[n-1]
		here.lap, here.start = last.lap, max(last.end, last.start)
		if last.step == current {
			here, done = last, stations[:n-1]
		} else if pathOrder(current) < pathOrder(last.step) {
			here.lap++
		}
	}
	out := append(pathDone(done), Station{Step: string(here.step), Lap: here.lap, State: pointHere, At: millis(here.start)})
	if state == stateAbandoned || state == stateMerged {
		return out, nil, here.lap, int64(here.start)
	}
	list := s.ahead(t, current)
	forecast, starts := s.forecast(t, state, here.start, list)
	for i, a := range list[1:] {
		next := Station{Step: string(a.step), Lap: here.lap, State: pointAhead, Minutes: a.minutes, At: starts[i+1]}
		if next.At != nil {
			next.Minutes = nil
		}
		out = append(out, next)
	}
	return out, forecast, here.lap, int64(here.start)
}

func pathDone(stations []station) []Station {
	out := make([]Station, 0, len(stations))
	for _, d := range stations {
		m := pathMinutes(d.end.Since(d.start))
		out = append(out, Station{Step: string(d.step), Lap: d.lap, State: pointDone, Minutes: &m})
	}
	return out
}

// WHY: まだ1回も起こしていないテーマは、採った時刻から数える
func (s folded) adoptedAt(round int) domain.Instant {
	var at domain.Instant
	for _, e := range s.snap.Entries {
		if e.Kind() == domain.RunEnded && e.Round() == round && e.Run().Step() == domain.StepIntake && e.Decision() == domain.GatePass {
			at = e.At()
		}
	}
	return at
}
