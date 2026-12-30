//declscope:core

package boardview

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/wording"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	whoAgent       = "agent"
	whoIndependent = "independent"
	whoMachine     = "machine"
	whoEngine      = "engine"

	fromStep   = "step"
	fromIntake = "intake"
	fromYou    = "you"

	endPass    = "pass"
	endBack    = "back"
	endAsk     = "ask"
	endAbandon = "abandon"

	backFindings = "findings"
	backCheck    = "check"
	backCriteria = "criteria"
	backCI       = "ci"
	backPrecheck = "precheck"
	backConflict = "conflict"
	backPublish  = "publish"
	backSteering = "steering"

	severityHigh   = "high"
	severityMedium = "medium"
	severityLow    = "low"
	verdictMet     = "met"

	failLimit     = 5
	pullBulletMax = 2
)

var (
	failMark   = regexp.MustCompile(`×|✗|FAIL|Error|error`)
	pullBullet = regexp.MustCompile(`(?m)^\s*[-*] +(.+)$`)
	// WHY: 置く・並べる・取り消すで型が分かれると、並んでいる要求を取り消せなくなる
	requestName = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-board-[1-9]\d*\.md$`)
)

func RequestName(name string) bool { return requestName.MatchString(name) }

type relay struct {
	s        folded
	t        theme
	stations []station
	seen     map[string]int
	placed   map[string]int
	checks   map[string]int
	subjects func([]string) map[string]string
}

func newRelay(s folded, t theme, stations []station, subjects func([]string) map[string]string) relay {
	r := relay{s: s, t: t, stations: stations, seen: map[string]int{}, placed: map[string]int{}, checks: map[string]int{}, subjects: subjects}
	for i, e := range s.snap.Entries {
		switch e.Kind() {
		case domain.Issued:
			r.seen[pathKey(e)] = i + 1
		case domain.CheckRan:
			r.checks[pathKey(e)]++
		}
	}
	for i, st := range stations {
		for _, u := range st.runs {
			r.placed[pathKey(u.issued)] = i
		}
	}
	return r
}

// WHY: 後の行まで読むと、前の駅の中身が、後の設計やレビューの物に替わる
func (r relay) before(u pathRun) []domain.Entry {
	return r.s.snap.Entries[:r.seen[pathKey(u.issued)]]
}

func (r relay) designIn(before []domain.Entry) *result.Design {
	if d, ok := engine.LastResult(before, r.t.lane, domain.StepDesign); ok && d.Design != nil {
		return d.Design
	}
	return &result.Design{}
}

func (r relay) runs(i int) []pathRun {
	if i < len(r.stations) {
		return r.stations[i].runs
	}
	return nil
}

// WHY: 並列スライスは同じ駅に混ざるので、レーンごとの最後の実行を合わせる
func (r relay) last(i int) []pathRun {
	var out []pathRun
	for _, u := range r.runs(i) {
		if n := slices.IndexFunc(out, func(o pathRun) bool { return o.issued.Lane() == u.issued.Lane() }); n >= 0 {
			out[n] = u
			continue
		}
		out = append(out, u)
	}
	return out
}

func (r relay) handoff(i int, id domain.StepID) Handoff {
	h := Handoff{Who: r.who(i, id), Did: Did{Commits: []string{}, Again: r.again(i)}}
	received := groups{language: r.s.snap.Language}
	// WHY: 起こす前に止まった実行には依頼文が無いので、受け取った物を数えない
	var given []pathRun
	for _, u := range r.runs(i) {
		if u.ended.NotStarted() {
			continue
		}
		given = slices.DeleteFunc(given, func(o pathRun) bool { return o.issued.Lane() == u.issued.Lane() })
		given = append(given, u)
	}
	for _, u := range given {
		r.receive(&received, i, id, u)
	}
	h.Received = received.list()
	h.Sent, h.Did.Count, h.Did.Commits = r.send(i, id)
	h.End, h.Back = r.end(i, id)
	return h
}

func (r relay) who(i int, id domain.StepID) Who {
	out := Who{Kind: whoAgent, Models: []string{}}
	switch id {
	case domain.StepReview:
		out.Kind = whoIndependent
	case domain.StepCheck:
		out.Kind = whoMachine
		return out
	case domain.StepPublish:
		out.Kind = whoEngine
		return out
	}
	for _, u := range r.runs(i) {
		if name := r.model(u.issued); !u.ended.NotStarted() && !slices.Contains(out.Models, name) {
			out.Models = append(out.Models, name)
		}
	}
	return out
}

func (r relay) model(issued domain.Entry) string {
	if name := r.s.snap.Reviewer; name != "" && issued.Seat() == engine.SeatIndependent {
		return wording.ModelName(wording.Model(name), r.s.snap.Language)
	}
	return wording.ModelName(wording.Model(issued.Model()), r.s.snap.Language)
}

// WHY: 通過判定で戻した実行は道に出るので、返答を受け取れずに起こし直した物だけを数える
func (r relay) again(i int) []Again {
	out := []Again{}
	list := r.runs(i)
	for n, u := range list {
		restarted := slices.ContainsFunc(list[n+1:], func(o pathRun) bool { return o.issued.Lane() == u.issued.Lane() })
		if !restarted || u.ended.Decision() != "" || u.ended.Reason() == "" {
			continue
		}
		why := string(u.ended.Reason())
		if m := slices.IndexFunc(out, func(a Again) bool { return a.Why == why }); m >= 0 {
			out[m].Count++
			continue
		}
		out = append(out, Again{Why: why, Count: 1})
	}
	return out
}

func (r relay) end(i int, id domain.StepID) (*string, *Back) {
	last := r.last(i)
	decided := make([]domain.GateDecision, 0, len(last))
	var back *Back
	for _, u := range last {
		decided = append(decided, u.ended.Decision())
		if u.ended.Decision() == domain.GateBack && back == nil {
			back = r.backOf(id, u)
		}
	}
	for _, end := range []struct {
		decision domain.GateDecision
		word     string
	}{{domain.GateAbandon, endAbandon}, {domain.GateAsk, endAsk}, {domain.GateBack, endBack}} {
		if slices.Contains(decided, end.decision) {
			if end.word != endBack {
				back = nil
			}
			return &end.word, back
		}
	}
	if len(decided) == 0 || slices.ContainsFunc(decided, func(d domain.GateDecision) bool { return d != domain.GatePass }) {
		return nil, nil
	}
	word := endPass
	return &word, nil
}

// WHY: 実装の「要件の誤り」で戻した物は、画面の理由の種類に当たる物が無いので出さない
func (r relay) backOf(id domain.StepID, u pathRun) *Back {
	res, ok := result.Decode(u.ended.StepResult())
	if !ok {
		return nil
	}
	// WHY: 件数は並べる項目から取る。別に数えると、理由の件数と、渡したものの並びが食い違う
	var listed sending
	switch {
	case id == domain.StepCheck:
		return &Back{Kind: backCheck}
	case id == domain.StepReview && res.Review != nil:
		listed.review(res.Review)
		return &Back{Kind: backFindings, Count: listed.g.at("severe", nil).Count + listed.g.at("findings", nil).Count}
	case id == domain.StepAccept && res.Accept != nil:
		listed.accept(res.Accept, r.judged(r.before(u)))
		return &Back{Kind: backCriteria, Count: listed.g.at("unmet", nil).Count}
	case id == domain.StepPublish && res.Publish != nil:
		for head, kind := range map[string]string{wrap.ConflictRefusal: backConflict, wrap.CIRefusal: backCI, wrap.PrePublishRefusal: backPrecheck} {
			if strings.HasPrefix(res.Publish.Refused, head) {
				return &Back{Kind: kind}
			}
		}
		return &Back{Kind: backPublish}
	}
	return nil
}

// WHY: 取り込んだ指定を足さないと判定の無い指定を数え落とす。指定は人の字なので整えるのは設計の条件だけ
func (r relay) judged(before []domain.Entry) *result.Design {
	d := r.designIn(before)
	for i := range d.Criteria {
		d.Criteria[i].Text = wording.Clean(d.Criteria[i].Text, r.s.snap.Language)
	}
	t, _ := progress.FoldWith(before, engine.Readings).ThemeAt(r.t.lane)
	for i, steer := range steersOf(before, r.t.lane)[:t.Heard()] {
		d.Criteria = append(d.Criteria, result.Criterion{ID: progress.SteerID(i + 1), Text: steer.Text})
	}
	return d
}

// WHY: 次の駅が追加の指定の直しのときだけ戻りにする。スライスの続きの実装は戻りではない
func (r relay) steeredBack(i int, path []Station) *Back {
	if i+1 >= len(path) || path[i+1].Step != string(domain.StepImplement) || pathOrder(domain.StepID(path[i].Step)) <= pathOrder(domain.StepImplement) {
		return nil
	}
	count := 0
	if runs := r.runs(i + 1); len(runs) > 0 {
		e := runs[0].issued
		o := shape.Order{Round: e.Round(), Lane: e.Lane(), Theme: e.Run().Target().Theme(), Slice: e.Run().Target().Slice()}
		count = len(engine.GivenTo(domain.StepImplement, o, r.before(runs[0])).Steers)
	} else if r.t.info.Fix() == "" {
		count = r.t.info.Steers() - r.t.info.Heard()
	}
	if count == 0 {
		return nil
	}
	return &Back{Kind: backSteering, Count: count}
}
