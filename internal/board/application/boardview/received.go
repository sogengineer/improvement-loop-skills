//declscope:core

package boardview

import (
	"slices"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/wording"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type receiving struct {
	r         relay
	g         *groups
	i         int
	o         shape.Order
	before    []domain.Entry
	themeLane string
	design    *result.Design
}

// WHY: 依頼文はその実行を出した時の記録から作るので、後の行まで読むと受け取っていない物が混じる
func (r relay) receive(g *groups, i int, id domain.StepID, u pathRun) {
	target, before := u.issued.Run().Target(), r.before(u)
	o := shape.Order{Round: u.issued.Round(), Lane: u.issued.Lane(), Theme: target.Theme(), Slice: target.Slice()}
	in := receiving{r: r, g: g, i: i, o: o, before: before, themeLane: progress.ThemeLane(o.Round, o.Theme), design: r.designIn(before)}
	given := engine.GivenTo(id, o, in.before)
	switch id {
	case domain.StepCheck:
		in.changes()
		return
	case domain.StepPublish:
		if a, ok := engine.LastResult(in.before, in.themeLane, domain.StepAccept); ok && a.Accept != nil {
			g.pullBody(r.stepFrom(i, domain.StepAccept), a.Accept.PullBodyText)
		}
		return
	case domain.StepDesign:
		for _, q := range engine.Adopted(in.before, o.Round, o.Theme) {
			g.add("request", &From{Kind: fromIntake}, q.Title)
		}
	case domain.StepImplement:
		in.implement(given.Back)
	case domain.StepReview:
		in.review()
	case domain.StepAccept:
		in.criteria()
		in.left()
	}
	in.notes(given)
	in.heard(given)
}

func (in receiving) criteria() {
	in.g.add("criteria", in.r.stepFrom(in.i, domain.StepDesign), criteriaTexts(in.design)...)
}

// WHY: 組み立てた1行は部分ごとに字を整える。まとめて整えると、記号を含む理由がかっこごと消える
func (in receiving) left() {
	for _, f := range wrap.LeftOf(in.before, in.themeLane) {
		said := in.r.s.snap.Language
		line := wording.Clean(f.Text, said)
		if f.Rebutted {
			line += message.New("（実装はこの指摘を退けた。理由: %s）", " (Implementation rebutted this finding. Reason: %s)", wording.Clean(f.Why, said)).In(said)
		}
		in.g.put("left", in.r.stepFrom(in.i, domain.StepReview), strings.ReplaceAll(line, "\n", " "))
	}
}

func (in receiving) implement(back domain.StepID) {
	if back != "" && back != domain.StepDesign {
		lines, more := fixLines(in.before, in.o.Lane, back, in.r.judged(in.before), in.r.s.snap.Language)
		from := in.r.stepFrom(in.i, back)
		for _, line := range lines {
			if back == domain.StepAccept {
				in.g.put("fix", from, line)
			} else {
				in.g.add("fix", from, line)
			}
		}
		in.g.cut("fix", more)
	}
	in.criteria()
	if back == "" || back == domain.StepDesign {
		for _, s := range in.design.Slices {
			in.g.add("slices", in.r.stepFrom(in.i, domain.StepDesign), s.Title)
		}
	}
}

func (in receiving) review() {
	in.changes()
	in.criteria()
	for n := len(in.before) - 1; n >= 0; n-- {
		if e := in.before[n]; e.Kind() == domain.RunEnded && e.Lane() == in.themeLane && e.Run().Step() == domain.StepCheck && e.Decision() == domain.GatePass {
			in.g.count("checks", in.r.stepFrom(in.i, domain.StepCheck), in.r.checks[pathKey(e)])
			break
		}
	}
}

func (in receiving) notes(given engine.Given) {
	if given.Handoff == nil {
		return
	}
	at, found := in.r.placed[pathKey(given.Last)]
	if !found {
		at = in.i
	}
	in.g.add("notes", &From{Kind: fromStep, At: &at}, given.Handoff.Notes)
}

func (in receiving) heard(given engine.Given) {
	var answers []engine.Heard
	for _, h := range given.Decided {
		// WHY: 追加の指定も Note を持つので、先に分けないと人の指示に混ざる
		if h.Steer > 0 {
			in.g.put("steering", &From{Kind: fromYou}, strings.TrimSpace(h.Note))
			continue
		}
		if h.Note != "" {
			in.g.add("instruction", &From{Kind: fromYou}, h.Note)
			continue
		}
		answers = append(answers, h)
	}
	for _, h := range append(answers, given.Answers...) {
		in.g.put("answer", &From{Kind: fromYou}, answerLine(h, in.r.s.snap.Language))
	}
}

func answerLine(h engine.Heard, l message.Language) string {
	title, choice := h.Chosen()
	line := wording.Clean(title, l) + " → " + wording.Clean(choice.Label, l)
	if h.Text != "" {
		line += message.New("。補足: %s", " · Note: %s", wording.Clean(h.Text, l)).In(l)
	}
	return line
}

// WHY: 戻した駅が見つからないことは無いが、外れても道の外の番号を指さない
func (r relay) stepFrom(i int, id domain.StepID) *From {
	at := i
	for n := min(i, len(r.stations)) - 1; n >= 0; n-- {
		if r.stations[n].step == id {
			at = n
			break
		}
	}
	return &From{Kind: fromStep, At: &at}
}

func (in receiving) changes() {
	var files []string
	for _, e := range in.before {
		if res, ok := result.Decode(e.StepResult()); ok && res.Implement != nil && domain.ThemeOf(e.Lane()) == in.themeLane && !domain.ThemeMainLane(e.Lane()) {
			files = append(files, res.Implement.Files...)
		}
	}
	slices.Sort(files)
	in.g.count("changes", in.r.stepFrom(in.i, domain.StepImplement), len(slices.Compact(files)))
}

func fixLines(entries []domain.Entry, lane string, back domain.StepID, design *result.Design, l message.Language) (lines []string, more int) {
	res, ok := engine.LastResult(entries, lane, back)
	switch {
	case !ok:
	case res.Check != nil:
		return failLines(res.Check.Failures)
	case res.Publish != nil:
		refused, cut := failLines(res.Publish.Refused)
		return refusedLines(refused, res.Publish.Refused, l), cut
	case res.Review != nil:
		for _, f := range res.Review.Findings {
			if f.Severity != severityLow {
				lines = append(lines, f.Text)
			}
		}
	case res.Accept != nil:
		// WHY: 依頼文に載るのは「満たさない」の判定だけ。確かめ漏れまで並べると、渡していない物を受け取ったと言う
		for _, c := range res.Accept.Criteria {
			if c.Verdict != verdictMet {
				lines = append(lines, criterionText(design, c.ID, l))
			}
		}
	}
	return lines, 0
}

// WHY: 落ちた検査の出力は長いので、失敗を示す字の行があればそれだけにして切る
func failLines(text string) (out []string, more int) {
	var all, marked []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || slices.Contains(all, line) {
			continue
		}
		all = append(all, line)
		if failMark.MatchString(line) {
			marked = append(marked, line)
		}
	}
	if len(marked) > 0 {
		all = marked
	}
	n := min(len(all), failLimit)
	return all[:n], len(all) - n
}
