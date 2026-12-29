//declscope:core

package boardview

import (
	"slices"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/wording"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: 画面の契約は欄の省略を許さないので、omitempty を付けない
type ThemeDetail struct {
	Schema   int       `json:"schema"`
	Why      []string  `json:"why"`
	Criteria []string  `json:"criteria"`
	Path     []Station `json:"path"`
	Handoffs []Handoff `json:"handoffs"`
	Steering Steering  `json:"steering"`
}

type Handoff struct {
	Who      Who     `json:"who"`
	Received []Group `json:"received"`
	Did      Did     `json:"did"`
	Sent     []Group `json:"sent"`
	End      *string `json:"end"`
	Back     *Back   `json:"back"`
}

type Who struct {
	Kind   string   `json:"kind"`
	Models []string `json:"models"`
}

type Group struct {
	Kind  string   `json:"kind"`
	From  *From    `json:"from"`
	Items []string `json:"items"`
	Count int      `json:"count"`
	More  int      `json:"more"`
}

type From struct {
	Kind string `json:"kind"`
	At   *int   `json:"at"`
}

type Did struct {
	Count   *int     `json:"count"`
	Commits []string `json:"commits"`
	Again   []Again  `json:"again"`
}

type Again struct {
	Why   string `json:"why"`
	Count int    `json:"count"`
}

type Back struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}

type Steering struct {
	Items   []SteerItem `json:"items"`
	Refused string      `json:"refused"`
}

type SteerItem struct {
	At   int64  `json:"at"`
	Text string `json:"text"`
	Done bool   `json:"done"`
}

func steersOf(entries []domain.Entry, lane string) []SteerItem {
	out := []SteerItem{}
	for _, e := range entries {
		if e.Kind() == domain.Steered && e.Lane() == lane {
			out = append(out, SteerItem{At: int64(e.At()), Text: strings.TrimSpace(e.Note())})
		}
	}
	return out
}

func (s folded) steering(t theme) Steering {
	out := Steering{Items: steersOf(t.entries, t.lane), Refused: string(engine.SteerBlocked(s.snap.Entries, t.lane))}
	for i := range out.Items {
		out.Items[i].Done = i < t.info.Heard()
	}
	return out
}

// WHY: 受け渡しは道の済みと今の駅に同じ並びで付く。別に数え直すと、駅と中身がずれる
func Detail(snap Snapshot, now domain.Instant, lane string, subjects func([]string) map[string]string) (ThemeDetail, bool) {
	s := newFolded(snap, now)
	for n := 1; n <= s.round; n++ {
		for _, name := range s.p.Round(n).Themes() {
			if of, _ := s.p.Theme(n, name); of.Lane() == lane {
				return s.detail(s.collect(of), subjects), true
			}
		}
	}
	return ThemeDetail{}, false
}

func (s folded) detail(t theme, subjects func([]string) map[string]string) ThemeDetail {
	stations := pathStations(t.entries)
	state := s.themeState(t, t.received(s.rec))
	current := s.currentStep(t, stations, state)
	out := ThemeDetail{Schema: Schema, Why: []string{}, Handoffs: []Handoff{}, Steering: s.steering(t)}
	out.Path, _, _, _ = s.path(t, stations, current, state)
	for _, q := range engine.Adopted(s.snap.Entries, t.info.Round(), t.info.Name()) {
		if q.Why != "" {
			out.Why = append(out.Why, wording.Clean(q.Why, s.snap.Language))
		}
	}
	if t.design != nil {
		out.Criteria = []string{}
		for _, c := range t.design.Criteria {
			out.Criteria = append(out.Criteria, wording.Clean(c.Text, s.snap.Language))
		}
	}
	r := newRelay(s, t, stations, subjects)
	for i, p := range out.Path {
		if p.State == pointAhead {
			break
		}
		h := r.handoff(i, domain.StepID(p.Step))
		// WHY: スライスが残る今の駅は、済んだ実行が全部通っていても進めている途中
		if p.State == pointHere && h.End != nil && *h.End == endPass && state != stateAbandoned && state != stateMerged {
			h.End = nil
		}
		if r.redone(i, out.Path) && h.End == nil {
			end := endBack
			h.End, h.Back = &end, &Back{Kind: backPublish}
		}
		if h.Back == nil {
			h.Back = r.steeredBack(i, out.Path)
		}
		out.Handoffs = append(out.Handoffs, h)
	}
	return out
}

// WHY: 公開で木が変わった「やり直す」は道が検査へ戻るので、戻りとして出さないと理由が無い
func (r relay) redone(i int, path []Station) bool {
	publish := pathOrder(domain.StepPublish)
	if i+1 >= len(path) || path[i].Step != string(domain.StepPublish) || pathOrder(domain.StepID(path[i+1].Step)) >= publish {
		return false
	}
	return slices.ContainsFunc(r.last(i), func(u pathRun) bool { return u.ended.Decision() == domain.GateRedo })
}
