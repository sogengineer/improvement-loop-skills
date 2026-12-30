// WHY: PR の本文と数字の表は同じ形式検証の記録を読むので、値の読み方が分かれないよう1か所に置く
package engine

import (
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	formalNoteChecked   = "checked"
	formalNoteNotNeeded = "not_needed"
	formalNoteSkipped   = "skipped"
	formalNoteFixed     = "fixed"
	formalNoteAccepted  = "accepted"
)

//declscope:shared
func formalNote(l message.Language, entries []domain.Entry, lane string) string {
	// WHY: 調べたのは設計の仕様だけなので、コードが正しいと読める言い方はここの文に足さない
	r, ok := LastResult(entries, lane, domain.StepDesign)
	if !ok || r.Design == nil || r.Design.FormalCheck == nil {
		return ""
	}
	check := r.Design.FormalCheck
	lines := []string{message.New("## 形式検証（設計の段階）", "## Formal verification (design stage)").In(l), ""}
	switch check.Verdict {
	case formalNoteChecked:
		lines = append(lines, formalNoteCheckedLines(l, check)...)
	case formalNoteNotNeeded:
		lines = append(lines, message.New("形式検証はしていません。要らないと判断しました。理由: %s",
			"Formal verification was not run: it was judged unnecessary. Reason: %s", formalNoteOneLine(check.Reason)).In(l))
	case formalNoteSkipped:
		lines = append(lines, formalNoteSkippedLines(l, check)...)
	default:
		return ""
	}
	return strings.Join(lines, "\n")
}

func formalNoteCheckedLines(l message.Language, check *result.FormalCheck) []string {
	found := formalNoteFound(check.Counterexamples)
	did := message.New("設計を写した仕様の上で、起きうる順番を機械に調べさせました。%s",
		"A machine explored the possible orderings on a specification copied from the design. %s", found)
	switch check.Method {
	case "lean":
		did = message.New("設計の判定を写した定義の上で、判定の性質を機械に確かめさせました。起きうる順番は調べていません。%s",
			"A machine checked properties of the decisions on definitions copied from the design. Possible orderings were not explored. %s", found)
	case "both":
		did = message.New("設計を写した仕様の上で、起きうる順番と判定の性質を機械に調べさせました。%s",
			"A machine explored the possible orderings and checked properties of the decisions on a specification copied from the design. %s", found)
	}
	lines := []string{
		did.In(l),
		message.New("調べたのは設計で、実際のコードではありません。実際のコードは、性質ごとの試験で確かめています。",
			"What was checked is the design, not the actual code. The actual code is verified by a test for each property.").In(l),
		"",
		message.New("- 形式検証をした理由: %s", "- Why it was verified: %s", formalNoteOneLine(check.Reason)).In(l),
		message.New("- 調べた対象: %s", "- What was checked: %s", formalNoteOneLine(check.Target)).In(l),
		message.New("- 調べた範囲: %s", "- Range checked: %s", formalNoteOneLine(check.Range)).In(l),
		"",
		message.New("<details><summary>調べた性質・反例・調べていない物</summary>",
			"<details><summary>Properties checked, counterexamples, and what was not checked</summary>").In(l),
		"",
	}
	for _, p := range check.Properties {
		lines = append(lines, message.New("- 性質: %s", "- Property: %s", formalNoteOneLine(p.Text)).In(l))
	}
	lines = append(lines, formalNoteExamples(l, check.Counterexamples, message.New("設計を直した", "design fixed"))...)
	for _, text := range check.NotChecked {
		lines = append(lines, message.New("- 調べていない物: %s", "- Not checked: %s", formalNoteOneLine(text)).In(l))
	}
	return append(lines, "", "</details>")
}

func formalNoteFound(examples []result.Counterexample) message.Text {
	fixed, accepted := 0, 0
	for _, x := range examples {
		switch x.State {
		case formalNoteFixed:
			fixed++
		case formalNoteAccepted:
			accepted++
		}
	}
	n := len(examples)
	switch {
	case n == 0:
		return message.New("反例は見つかりませんでした。", "No counterexample was found.")
	case fixed == n && n == 1:
		return message.New("反例は 1 件で、実装の前に設計を直しました。", "There was 1 counterexample, and the design was fixed before implementation.")
	case fixed == n:
		return message.New("反例は %d 件で、%d 件とも実装の前に設計を直しました。",
			"There were %d counterexamples, and the design was fixed for all %d before implementation.", n, n)
	}
	return message.New("反例は %d 件で、実装の前に設計を直したのは %d 件、人が残すと決めたのは %d 件です。",
		"Counterexamples: %d. Design fixed before implementation: %d. A person decided to leave: %d.", n, fixed, accepted)
}

// WHY: 上限で止まった後の直しは調べ直していないので、直したとだけ書くと確かめた物に読める
func formalNoteSkippedLines(l message.Language, check *result.FormalCheck) []string {
	why := map[string]message.Text{
		"no_plugin":  message.New("proofsniff が使えません。", "proofsniff is not available."),
		"no_docker":  message.New("Docker が無いか、動いていません。", "Docker is missing or not running."),
		"collision":  message.New("ほかの重い検査とぶつかりました。", "It collided with another heavy check."),
		"denied":     message.New("操作が断られました。", "An operation was denied."),
		"time_limit": message.New("時間の上限に達しました。", "The time limit was reached."),
	}
	reason, ok := why[check.Skip]
	if !ok {
		reason = message.New("%s", "%s", formalNoteOneLine(check.Reason))
	}
	rest := message.New("順番の穴は、機械では調べていません。", "Ordering gaps were not checked by machine.")
	if len(check.Counterexamples) > 0 {
		rest = message.New("順番の穴は、機械では調べ切れていません。", "Ordering gaps were not fully checked by machine.")
	}
	lines := make([]string, 0, len(check.Counterexamples)+2)
	lines = append(lines, message.New("形式検証は飛ばしました。理由: %s%s", "Formal verification was skipped. Reason: %s %s", reason, rest).In(l))
	if len(check.Counterexamples) == 0 {
		return lines
	}
	return append(append(lines, ""), formalNoteExamples(l, check.Counterexamples,
		message.New("直した設計の調べ直しは終わっていない", "the fixed design has not been fully rechecked"))...)
}

func formalNoteExamples(l message.Language, examples []result.Counterexample, fixed message.Text) []string {
	lines := make([]string, 0, len(examples))
	for _, x := range examples {
		state := message.New("直っていない", "not fixed")
		switch x.State {
		case formalNoteFixed:
			state = fixed
		case formalNoteAccepted:
			state = message.New("人が残すと決めた", "a person decided to leave it")
		}
		lines = append(lines, message.New("- 反例: %s（%s）", "- Counterexample: %s (%s)", formalNoteOneLine(x.Order), state).In(l))
	}
	return lines
}

// WHY: 改行が残ると箇条が途中で切れ、後ろの文が折りたたみや見出しを崩す
func formalNoteOneLine(text string) string { return strings.Join(strings.Fields(text), " ") }

type formalNoteTally struct {
	designs  int
	tokens   int64
	returned int
}

//declscope:shared
func formalNoteFigure(entries []domain.Entry, round int) (message.Text, bool) {
	// WHY: 数えるのは通った設計だけで、トークンには問いや差し戻しで終わった試行の分も足す
	prefix := progress.RoundLane(round) + "/"
	tallies := map[string]*formalNoteTally{formalNoteChecked: {}, formalNoteNotNeeded: {}, formalNoteSkipped: {}}
	spent, latest := map[string]int64{}, map[string]*formalNoteTally{}
	examples, found := 0, false
	for _, e := range entries {
		if e.Kind() != domain.RunEnded || !strings.HasPrefix(e.Lane(), prefix) {
			continue
		}
		switch e.Run().Step() {
		case domain.StepImplement:
			if t := latest[domain.ThemeOf(e.Lane())]; t != nil && e.Decision() == domain.GateBack {
				t.returned++
			}
		case domain.StepDesign:
			u := e.Usage()
			spent[e.Lane()] += u.Input() + u.Output() + u.Cache()
			if e.Decision() != domain.GatePass {
				continue
			}
			tokens := spent[e.Lane()]
			delete(spent, e.Lane())
			delete(latest, e.Lane())
			r, ok := judgedResult(e, domain.StepDesign)
			if !ok || r.Design == nil || r.Design.FormalCheck == nil {
				continue
			}
			t, known := tallies[r.Design.FormalCheck.Verdict]
			if !known {
				continue
			}
			t.designs++
			t.tokens += tokens
			latest[e.Lane()], found = t, true
			examples += len(r.Design.FormalCheck.Counterexamples)
		}
	}
	checked, notNeeded, skipped := tallies[formalNoteChecked], tallies[formalNoteNotNeeded], tallies[formalNoteSkipped]
	return message.New("した %d 件（トークン %d・設計へ戻った %d 回）・しなかった %d 件（トークン %d・設計へ戻った %d 回）・飛ばした %d 件（トークン %d・設計へ戻った %d 回）・見つかった反例 %d 件",
		"verified %d (tokens %d, returned to design %d), not needed %d (tokens %d, returned to design %d), skipped %d (tokens %d, returned to design %d), counterexamples found %d",
		checked.designs, checked.tokens, checked.returned, notNeeded.designs, notNeeded.tokens, notNeeded.returned,
		skipped.designs, skipped.tokens, skipped.returned, examples), found
}
