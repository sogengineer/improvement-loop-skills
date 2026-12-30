//declscope:core

package engine

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func (b Briefs) documents(id domain.StepID, in wrap.BriefInputs) string {
	o := in.Order
	switch id {
	case domain.StepIntake:
		return "- 人の要求の受け箱: " + orText(b.requests) + retroRequests(in.Entries, o.Round-1) + pulls(in.Entries)
	case domain.StepDesign:
		return adoptedRequest(in.Entries, o.Round, o.Theme) + b.originals(in.Entries, o.Round, o.Theme) + defectReports(in.Entries, progress.ThemeLane(o.Round, o.Theme))
	case domain.StepRetro:
		return FiguresTableIn(in.Entries, o.Round, nil, b.language)
	}
	return adoptedRequest(in.Entries, o.Round, o.Theme) + "\n" + designSummary(in.Entries, progress.ThemeLane(o.Round, o.Theme))
}

func retroRequests(entries []domain.Entry, round int) string {
	if round < 1 {
		return ""
	}
	r, ok := LastResult(entries, progress.RoundLane(round), domain.StepRetro)
	if !ok || r.Retro == nil || len(r.Retro.Requests) == 0 {
		return ""
	}
	lines := []string{"", "- 前の周の振り返りからの要求:"}
	for _, q := range r.Retro.Requests {
		lines = append(lines, "  - "+q.Title+": "+q.Text)
	}
	return strings.Join(lines, "\n")
}

func pulls(entries []domain.Entry) string {
	prs := pullNumbers(entries)
	if len(prs) == 0 {
		return ""
	}
	numbers := make([]int, 0, len(prs))
	for n := range prs {
		numbers = append(numbers, n)
	}
	slices.Sort(numbers)
	lines := []string{"", "- ループが出した PR:"}
	for _, n := range numbers {
		lines = append(lines, fmt.Sprintf("  - #%d（%s）", n, prs[n]))
	}
	return strings.Join(lines, "\n")
}

func Adopted(entries []domain.Entry, round int, theme string) []result.Request {
	r, ok := LastResult(entries, progress.RoundLane(round), domain.StepIntake)
	if !ok || r.Intake == nil {
		return nil
	}
	var out []result.Request
	for _, q := range r.Intake.Requests {
		if q.Theme == theme && q.Verdict == verdictAdopt {
			out = append(out, q)
		}
	}
	return out
}

func adoptedRequest(entries []domain.Entry, round int, theme string) string {
	var lines []string
	for _, q := range Adopted(entries, round, theme) {
		lines = append(lines, fmt.Sprintf("- 採った要求: %s %s（出どころ %s）", q.ID, q.Title, q.Source))
		if q.Why != "" {
			lines = append(lines, "  - なぜ: "+strings.ReplaceAll(q.Why, "\n", " "))
		}
	}
	if len(lines) == 0 {
		return "- 採った要求: 記録に無い"
	}
	return strings.Join(lines, "\n")
}

// WHY: 「なぜ」は字数の上限で縮むので、人が書いた条件や範囲は元のファイルにしか残らない
func (b Briefs) originals(entries []domain.Entry, round int, theme string) string {
	if !slices.ContainsFunc(Adopted(entries, round, theme), func(q result.Request) bool { return progress.NewAdopted(q.Theme, q.Source).Human() }) {
		return ""
	}
	return "\n- 人の要求の受け箱（採った要求の元の文を、id か題で探して読む。見つからなければ、上の「なぜ」だけで進める）: " + orText(b.requests)
}

// WHY: 通った設計より前の申告と、その後で通ったレーンの申告も渡すと、もう直した不足をまた設計に足す
func defectReports(entries []domain.Entry, lane string) string {
	open := map[string]string{}
	for _, e := range entries {
		passed := e.Decision() == domain.GatePass
		if recorded(e, lane, domain.StepDesign) && passed {
			open = map[string]string{}
		}
		r, ok := result.Decode(e.StepResult())
		switch {
		case !ok || r.Implement == nil || !strings.HasPrefix(e.Lane()+"/", lane+"/"):
		case passed:
			delete(open, e.Lane())
		case r.Implement.Defect != "":
			open[e.Lane()] = r.Implement.Defect
		}
	}
	lines := make([]string, 0, len(open))
	for from, why := range open {
		lines = append(lines, "\n- 実装からの申告（設計へ戻した訳。設計書とスライスの files に反映する。レーン "+from+"）: "+strings.ReplaceAll(why, "\n", " "))
	}
	slices.Sort(lines)
	return strings.Join(lines, "")
}

func designSummary(entries []domain.Entry, lane string) string {
	r, ok := LastResult(entries, lane, domain.StepDesign)
	if !ok || r.Design == nil {
		return "- 設計: 記録に無い"
	}
	lines := []string{"- 設計の文書: " + r.Design.Document, "- 受け入れの条件:"}
	for _, c := range r.Design.Criteria {
		lines = append(lines, fmt.Sprintf("  - %s: %s（確かめ方: %s）", c.ID, c.Text, c.Verify))
	}
	lines = append(lines, "- スライス:")
	for _, s := range r.Design.Slices {
		lines = append(lines, fmt.Sprintf("  - %s %s（先行 %s・触るファイル %s）", s.ID, s.Title, orNone(s.Needs), orNone(s.Files)))
	}
	return strings.Join(lines, "\n")
}

// WHY: 本文の無い古い記録がある。代わりを組まないと、空の本文で PR を出す
func pullBody(l message.Language, in wrap.BriefInputs) string {
	o := in.Order
	lane := progress.ThemeLane(o.Round, o.Theme)
	body := lastOf(in.Entries, lane, domain.StepAccept, pullBodyText)
	if body == "" {
		body = shortBody(l, Adopted(in.Entries, o.Round, o.Theme))
	}
	for _, note := range []string{fallbackText(l, in.Entries, o.Round, lane), in.GuardNote, formalNote(l, in.Entries, lane)} {
		if note != "" {
			body = strings.TrimRight(body, "\n") + "\n\n" + note + "\n"
		}
	}
	return body
}

func pullBodyText(r *result.Step) string {
	if r.Accept == nil {
		return ""
	}
	return r.Accept.PullBodyText
}

func shortBody(l message.Language, requests []result.Request) string {
	titles, whys := make([]string, 0, len(requests)), make([]string, 0, len(requests))
	for _, q := range requests {
		titles = append(titles, q.Title)
		if q.Why != "" {
			whys = append(whys, strings.ReplaceAll(q.Why, "\n", " "))
		}
	}
	listed := func(items []string) string {
		if len(items) == 0 {
			return message.New("なし", "Not recorded").In(l)
		}
		return strings.Join(items, message.New("・", "; ").In(l))
	}
	return message.New("## そもそもこの PR は何か\n\n- 何を変えたか: %s\n- なぜ要るか: %s\n",
		"## What this PR is about\n\n- What changed: %s\n- Why it is needed: %s\n", listed(titles), listed(whys)).In(l)
}

func fallbackNote(entries []domain.Entry, round int, lane string) string {
	return fallbackText(message.Japanese, entries, round, lane)
}

// WHY: 始まりの行だけで数えると、起こせなかった独立レビューまで代わりの席で取ったと本文に書く
func fallbackText(l message.Language, entries []domain.Entry, round int, lane string) string {
	issued := map[int64]domain.Entry{}
	var seats []string
	for _, e := range entries {
		if e.Lane() != lane || e.Round() != round {
			continue
		}
		switch e.Kind() {
		case domain.Issued:
			if e.Run().Step() == domain.StepReview && e.Seat() == SeatFallback {
				issued[e.Token()] = e
			}
		case domain.Spawned:
			if i, ok := issued[e.Token()]; ok {
				seats = append(seats, i.Model())
				delete(issued, e.Token())
			}
		}
	}
	if len(seats) == 0 {
		return ""
	}
	level := sameModelNote
	if l == message.English {
		level = "another session of the same model"
	}
	return message.New("独立レビューは、使用量の上限のため代わりの席（%s）で取った回があります。このため独立性は「%s」の水準です。",
		"Some independent reviews ran on the fallback seat (%s) because of the usage limit, so their independence is only at the level of \"%s\".", seats[len(seats)-1], level).In(l)
}

const sameModelNote = "同モデル別セッション"
