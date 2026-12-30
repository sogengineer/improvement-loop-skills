//declscope:core

package progress

import (
	"strconv"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: 戻したステップとその後ろの通過を、この並びで外す。並べ替えると、外れる物が変わる
var afterCheck = []domain.StepID{domain.StepReview, domain.StepAccept, domain.StepPublish}

// WHY: read が nil だと採ったテーマとスライスの分けが読めず、周の intake の後へ進めない
func FoldWith(entries []domain.Entry, read Readings) Progress {
	p := Progress{round: map[int]*Round{}, themes: map[string]*Theme{}, lanes: map[string]*Lane{}}
	trees := map[string]string{}
	for _, e := range entries {
		switch e.Kind() {
		case domain.LoopStarted:
			p.rounds = e.Rounds()
		case domain.CheckRan:
			trees[treeKey(e.Lane(), e.Token())] = e.Tree()
		case domain.Answered:
			p.answered(e.Lane(), e.Answer())
		case domain.InstructionKind:
			p.instruct(e)
		case domain.Steered:
			p.steer(e)
		case domain.Issued:
			p.lane(e.Lane()).running = true
			p.steer(e)
		case domain.RunEnded:
			p.end(e, read, trees[treeKey(e.Lane(), e.Token())])
		}
	}
	return p
}

// WHY: 取り込んだ数を通過の時に数えると、起動の後に届いてエージェントが見ていない指定まで済みになる
func (p Progress) steer(e domain.Entry) {
	t, ok := p.themes[e.Lane()]
	step := e.Run().Step()
	switch {
	case !ok:
	case e.Kind() == domain.Steered:
		t.steers++
	case step == domain.StepDesign || step == domain.StepImplement:
		t.taken = t.steers
	}
}

func treeKey(lane string, token int64) string {
	return lane + "#" + strconv.FormatInt(token, 10)
}

func (p Progress) lane(name string) *Lane {
	l, ok := p.lanes[name]
	if !ok {
		l = &Lane{name: name, attempts: map[domain.StepID]int{}, answers: map[domain.StepID]bool{}}
		p.lanes[name] = l
	}
	return l
}

func (p Progress) roundAt(n int) *Round {
	r, ok := p.round[n]
	if !ok {
		r = &Round{number: n}
		p.round[n] = r
	}
	return r
}

func (p Progress) theme(round int, name string) *Theme {
	key := ThemeLane(round, name)
	t, ok := p.themes[key]
	if !ok {
		t = &Theme{round: round, name: name, done: map[string]bool{}, used: map[string]bool{}, passed: map[domain.StepID]bool{}}
		p.themes[key] = t
		r := p.roundAt(round)
		r.themes = append(r.themes, name)
	}
	return t
}

// WHY: 人の指示の行は実行（Run）を持たないので、周とテーマはレーンの名から引く
func (p Progress) owner(lane string) (int, string, bool) {
	parts := strings.Split(lane, "/")
	n, err := strconv.Atoi(strings.TrimPrefix(parts[0], "r"))
	if err != nil || !strings.HasPrefix(parts[0], "r") {
		return 0, "", false
	}
	if len(parts) == 1 {
		return n, "", true
	}
	return n, parts[1], true
}

// WHY: スライスが欠けたテーマは PR まで行けないので、スライスのレーンをやめたらテーマも閉じる
func (p Progress) instruct(e domain.Entry) {
	if e.Lane() == "" {
		return
	}
	l := p.lane(e.Lane())
	switch e.Instruction() {
	case domain.Retry:
		l.attempts = map[domain.StepID]int{}
		// WHY: レビューの試行の数と一緒に戻す。片方だけ戻すと、中の指摘が直されずに通るか、直す前に止まる
		if t, ok := p.themes[e.Lane()]; ok {
			t.reviewBacks = 0
		}
	case domain.Abandon:
		l.closed = true
		if n, name, ok := p.owner(e.Lane()); ok && domain.ThemeMainLane(e.Lane()) {
			t := p.theme(n, name)
			t.merge(strings.Split(e.Lane(), "/")[2]).closed, t.prOpen = true, false
			return
		}
		p.abandon(e.Lane())
	}
}

func (p Progress) abandon(lane string) {
	n, name, ok := p.owner(lane)
	switch {
	case !ok:
	case name == "":
		p.roundAt(n).closed = true
	default:
		p.theme(n, name).closed = true
	}
}

// WHY: 字が空の行はランナーが問いを閉じた行で、結ぶと依頼文が人の答えとして扱う
func (p Progress) answered(name, text string) {
	l := p.lane(name)
	if l.asking && text != "" {
		l.answers[l.asked] = true
	}
	l.asking = false
}

func (p Progress) end(e domain.Entry, read Readings, tree string) {
	run := e.Run()
	step := run.Step()
	l := p.lane(e.Lane())
	l.running = false
	if e.Outcome() == domain.Deferred {
		return
	}
	if e.Reason() != domain.ReplyRecorded {
		l.attempts[step]++
		return
	}
	var rd Reading
	if read != nil {
		rd = read(e)
	}
	var t *Theme
	if name := run.Target().Theme(); name != "" {
		t = p.theme(e.Round(), name)
	}
	if step == domain.StepPublish && t != nil && rd.State() != "" {
		t.undrafted = rd.State() == stateOpen
	}
	if t != nil && domain.ThemeMainLane(e.Lane()) {
		p.endLane(e, l, rd)
		t.endMerge(e, rd, tree)
		return
	}
	if step == domain.StepPublish && t != nil && rd.Tree() != "" && rd.Tree() != t.checkedTree {
		t.version++
	}
	p.endLane(e, l, rd)
	switch e.Decision() {
	case domain.GatePass:
		p.pass(e, t, rd, tree)
	case domain.GateBack:
		back(step, t)
	case domain.GateAbandon:
		p.abandon(e.Lane())
	}
}

// WHY: main の取り込みで木が動いた「やり直す」を数えると、main が動くだけで試行の上限に達する
func (p Progress) endLane(e domain.Entry, l *Lane, rd Reading) {
	step := e.Run().Step()
	switch e.Decision() {
	case domain.GatePass:
		delete(l.attempts, step)
		delete(l.answers, step)
	case domain.GateRedo, domain.GateBack:
		if !e.MovedTree() {
			l.attempts[step]++
		}
	case domain.GateAsk:
		l.asking, l.asked = true, step
		if e.NotStarted() || rd.Unbound() {
			l.asked = "" // WHY: ステップへの答えに数えると、DB の形を変える設計が人の承認なしで通る
		}
	}
	if e.Closes() {
		l.closed = true
	}
}

// WHY: 実装の結果は木のハッシュを持たないので、実装が通れば木が変わったとして検査し直す
func (p Progress) pass(e domain.Entry, t *Theme, rd Reading, tree string) {
	run := e.Run()
	if t == nil {
		p.passRound(e.Round(), run.Step(), rd)
		return
	}
	switch run.Step() {
	case domain.StepDesign:
		t.designed, t.heard = true, t.taken
		if slices := rd.Slices(); slices != nil {
			t.slices, t.criteria = distinct(slices), rd.Criteria()
		}
	case domain.StepImplement:
		switch s := run.Target().Slice(); {
		case s != "":
			t.done[s], t.used[s] = true, true
		case t.fix != "":
			t.fix = ""
		case t.Steered():
			// WHY: コミットが無くても合格を外す。残すと、指定を見ていないレビューと受け入れのまま公開する
			t.heard, t.reviewBacks, t.passed = t.taken, 0, map[domain.StepID]bool{}
		}
		t.version++
		// WHY: 前の合格を残すと、直したコミットを誰もレビューせず、残った指摘も本文に無い PR が出る
		if rd.Commits() > 0 {
			t.passed = map[domain.StepID]bool{}
		}
	case domain.StepCheck:
		if tree == "" {
			tree = rd.Tree()
		}
		t.checked, t.checkedTree, t.everChecked = t.version, tree, true
	case domain.StepReview:
		// WHY: 受け入れをレビューより先に通した古い記録で合格を残すと、残った指摘が本文に載らない
		t.passed = map[domain.StepID]bool{domain.StepReview: true}
	case domain.StepAccept:
		t.passed[domain.StepAccept] = true
	case domain.StepPublish:
		t.passed[run.Step()] = true
		t.closed = true
		t.notePR(rd)
	}
}

func (p Progress) passRound(n int, step domain.StepID, rd Reading) {
	switch step {
	case domain.StepIntake:
		p.roundAt(n).intake = true
		for _, a := range rd.Themes() {
			t := p.theme(n, a.Theme())
			t.human, t.branch = a.Human(), a.Branch()
		}
	case domain.StepRetro:
		p.roundAt(n).closed = true
	}
}

// WHY: 要件の誤りは設計からやり直すので、取り込みと通過を残すと実装やレビューを飛ばす
func back(step domain.StepID, t *Theme) {
	if t == nil {
		return
	}
	if step == domain.StepImplement {
		t.defects++
		t.designed, t.fix = false, ""
		t.done, t.passed = map[string]bool{}, map[domain.StepID]bool{}
		return
	}
	t.fix = step
	if step == domain.StepReview {
		t.reviewBacks++
	}
	from := false
	for _, s := range afterCheck {
		from = from || s == step
		if from {
			delete(t.passed, s)
		}
	}
}

func distinct(slices []Slice) []Slice {
	seen := map[string]bool{}
	out := make([]Slice, 0, len(slices))
	for _, s := range slices {
		if s.ID() == "" || seen[s.ID()] {
			continue
		}
		seen[s.ID()] = true
		out = append(out, s)
	}
	return out
}
