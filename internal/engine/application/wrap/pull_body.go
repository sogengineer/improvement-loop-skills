//declscope:core

// WHY: 本文は記録の指摘と要求に照らすので、返答だけを見る reply の形の表では確かめられない
package wrap

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	bodyLineMax        = 30
	bodyRuneMax        = 2000
	englishBodyRuneMax = 4000
)

const pullBodyRemaining = "## 残した指摘"

var pullBodySections = []string{"## そもそもこの PR は何か", "<summary>背景と直し方</summary>", "<summary>何が変わり、何が変わらないか</summary>",
	"## レビューで見てほしいこと", "## 動作確認", pullBodyRemaining}

type bodyRules struct {
	language  message.Language
	sections  []string
	remaining string
	runeMax   int
	judged    *regexp.Regexp
	nothing   string
	markdown  bool
	id        *regexp.Regexp
}

var japaneseBody = bodyRules{message.Japanese, pullBodySections, pullBodyRemaining, bodyRuneMax, bodyJudged, "なし", false, regexp.MustCompile(`[^0-9]`)}

const englishRemaining = "## Findings left open"

// WHY: met と英字だけの id（export など）は英語の普通の語なので、照らすと正しい本文を断る
var englishBody = bodyRules{
	language: message.English,
	sections: []string{"## What this PR is about", "<summary>Background and approach</summary>", "<summary>What changes and what stays the same</summary>",
		"## What to look at in review", "## How it was checked", englishRemaining},
	remaining: englishRemaining,
	runeMax:   englishBodyRuneMax,
	judged:    regexp.MustCompile(`(?i)\b(unmet|unverifiable)\b`),
	nothing:   "None",
	markdown:  true,
	id:        regexp.MustCompile(`[A-Za-z].*[0-9]|[0-9].*[A-Za-z]`),
}

var (
	bodyPaths  = regexp.MustCompile("[^\\s（）()「」`]*(?:/Users/|/home/|/private/|/tmp/|agent-reports|agent-worktrees)[^\\s（）()「」`]*")
	bodyHex    = regexp.MustCompile(`\b[0-9a-fA-F]{7,}\b`)
	bodyJudged = regexp.MustCompile(`\b(met|unmet|unverifiable)\b`)
	bodyURL    = regexp.MustCompile(`https?://[^\s)）]+`)
	bodyDoc    = regexp.MustCompile("(?:[^\\s　（）()「」\\[\\]\"'`、。/*<>]+/)*docs/[^\\s　（）()「」\\[\\]\"'`、。*<>]+?\\.md")
	bodyBullet = regexp.MustCompile(`^([-*]|\d+\.) `)
	bodyMarks  = regexp.MustCompile(`^(?:(?:[-*+>]|#+|\d+[.)])\s+)*`)
)

// WHY: 形式検証の文も PR の本文に載るので、本文と同じ見分け方にする
func LocalPatterns() (paths, hashes *regexp.Regexp) { return bodyPaths, bodyHex }

// WHY: PR は人が読むので記録の写しを出さない。直す所は1回の差し戻しで直せるように全部返す
func PullBodyProblems(text string, left int, ids []string, hasDoc func(string) bool) []string {
	return japaneseBody.problems(text, left, ids, hasDoc)
}

func EnglishPullBodyProblems(text string, left int, ids []string, hasDoc func(string) bool) []string {
	return englishBody.problems(text, left, ids, hasDoc)
}

func (r bodyRules) say(t message.Text) string { return t.In(r.language) }

func (r bodyRules) problems(text string, left int, ids []string, hasDoc func(string) bool) []string {
	lines := strings.Split(text, "\n")
	problems := append(r.sectionProblems(lines, left), r.bannedProblems(text, ids)...)
	for _, doc := range bodyDoc.FindAllString(bodyURL.ReplaceAllString(text, ""), -1) {
		if !hasDoc(doc) {
			problems = append(problems, r.say(message.New("本文が指す %s がブランチに無い。ある文書を指すか、指すのをやめる",
				"The description points to %s, which is not on the branch. Point to a document that exists, or drop the reference", doc)))
		}
	}
	if shown, runes := r.shownOutside(lines); shown > bodyLineMax || runes > r.runeMax {
		problems = append(problems, r.say(message.New("畳む欄の外が %d 行・%d 字ある。空行を除いて %d 行・%d 字までにする（長い説明は <details> に畳む）",
			"Outside the folds there are %d lines and %d characters. Keep it to %d lines, not counting blank ones, and %d characters (fold long explanations in <details>)", shown, runes, bodyLineMax, r.runeMax)))
	}
	return problems
}

// WHY: 英語は行の途中やコードの囲みの <details> を畳む欄と数えると、見えている行が上限を抜ける
func (r bodyRules) shownOutside(lines []string) (shown, runes int) {
	folded, kinds := 0, r.lineKinds(lines)
	for i, line := range lines {
		t := strings.TrimSpace(line)
		opens, closes := strings.Count(line, "<details"), strings.Count(line, "</details>")
		if r.markdown {
			if kinds[i] != bodySeen || !strings.HasPrefix(t, "<details") {
				opens = 0
			}
			if kinds[i] != bodySeen {
				closes = 0
			}
		}
		folded += opens
		if folded == 0 && t != "" {
			shown, runes = shown+1, runes+utf8.RuneCountInString(line)
		}
		folded -= closes
		if r.markdown {
			folded = max(folded, 0)
		}
	}
	return shown, runes
}

type bodyLine int

const (
	bodySeen bodyLine = iota
	bodyCode
	bodyComment
)

var bodyFence = regexp.MustCompile("^(`{3,}|~{3,})(.*)$")

// WHY: コードの囲みとコメントの中は画面に見出しとして出ないので、数えると見出しの欠けた本文が通る
func (r bodyRules) lineKinds(lines []string) []bodyLine {
	kinds := make([]bodyLine, len(lines))
	if !r.markdown {
		return kinds
	}
	fence, comment := "", false
	for i, line := range lines {
		t := strings.TrimSpace(line)
		m := bodyFence.FindStringSubmatch(t)
		switch {
		case fence != "":
			kinds[i] = bodyCode
			// WHY: 短い囲みや別の字の囲みは中身なので、閉じたと数えると後ろの行が見えることになる
			if m != nil && strings.HasPrefix(m[1], fence) && strings.TrimSpace(m[2]) == "" {
				fence = ""
			}
		case comment || strings.HasPrefix(t, "<!--"):
			kinds[i], comment = bodyComment, !strings.Contains(t, "-->")
		case m != nil && (m[1][0] != '`' || !strings.Contains(m[2], "`")):
			kinds[i], fence = bodyCode, m[1]
		}
	}
	return kinds
}

func (r bodyRules) headingAt(lines []string, kinds []bodyLine, mark string) int {
	for i, line := range lines {
		if kinds[i] == bodySeen && r.heads(line, mark) {
			return i
		}
	}
	return -1
}

func (r bodyRules) heads(line, mark string) bool {
	t, folding := strings.TrimSpace(line), strings.HasPrefix(mark, "<")
	// WHY: 字下げした行はコードと出て、文の途中の <summary> は畳む欄の見出しにならない
	if r.markdown && (strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t") ||
		folding && !strings.HasPrefix(t, "<details") && !strings.HasPrefix(t, "<summary")) {
		return false
	}
	return t == mark || folding && strings.Contains(line, mark)
}

func (r bodyRules) sectionProblems(lines []string, left int) []string {
	var problems []string
	var at []int
	kinds := r.lineKinds(lines)
	for _, mark := range r.sections {
		i := r.headingAt(lines, kinds, mark)
		if i < 0 {
			problems = append(problems, r.say(message.New("節 %s が無い。見本の節を見本の順に書く（畳む節は <details><summary>…</summary> の形）",
				"The section %s is missing. Write the sections of the sample in its order (a folded section has the form <details><summary>…</summary>)", mark)))
		}
		at = append(at, i)
	}
	if len(problems) > 0 {
		return problems
	}
	if !slices.IsSorted(at) || len(slices.Compact(slices.Clone(at))) < len(at) {
		return []string{r.say(message.New("節の順が違う。節ごとに行を分け、%s の順にする",
			"The sections are out of order. Give each its own line, in the order %s", strings.Join(r.sections, " → ")))}
	}
	at = append(at, len(lines))
	for n, mark := range r.sections {
		var said []string
		bullets := 0
		for j := at[n] + 1; j < at[n+1]; j++ {
			line := lines[j]
			t := strings.TrimSpace(line)
			if r.markdown {
				t = strings.TrimSpace(strings.TrimSuffix(t, "</details>"))
			}
			if t != "" && kinds[j] != bodyComment && !strings.HasPrefix(t, "<details") && t != "</details>" {
				said = append(said, t)
			}
			if kinds[j] == bodySeen && bodyBullet.MatchString(line) {
				bullets++
			}
		}
		if r.saysNothing(said) {
			problems = append(problems, r.say(message.New("節 %s が空か「%s」だけ。書くことが無ければ、無いことと理由を文で書く",
				"The section %s is empty or says only \"%s\". If there is nothing to write, say so and why in a sentence", mark, r.nothing)))
		}
		if mark == r.remaining && bullets < left {
			problems = append(problems, r.say(message.New("節 %s の箇条が %d 件で、依頼文の残した指摘は %d 件。1件につき行頭が - の箇条を1つ書く（多ければ <details> に畳む）",
				"The section %s has too few bullets (%d). Findings left open in the prompt: %d. Write one bullet starting with - for each (fold them in <details> if there are many)", mark, bullets, left)))
		}
	}
	return problems
}

// WHY: 行ごとに記号を外さないと、番号付きの箇条や強調で書いた None だけの節が通る
func (r bodyRules) saysNothing(said []string) bool {
	if r.markdown {
		return !slices.ContainsFunc(said, func(line string) bool {
			word := strings.Trim(bodyMarks.ReplaceAllString(line, ""), "-*_~` .")
			return word != "" && !strings.EqualFold(word, r.nothing)
		})
	}
	only := strings.Trim(strings.Join(said, ""), "-* 。.")
	return only == "" || strings.EqualFold(only, r.nothing)
}

func (r bodyRules) bannedProblems(text string, ids []string) []string {
	var found []string
	found = append(found, bodyPaths.FindAllString(text, -1)...)
	for _, h := range bodyHex.FindAllString(text, -1) {
		if strings.ContainsAny(h, "0123456789") && strings.ContainsAny(h, "abcdefABCDEF") {
			found = append(found, h)
		}
	}
	judged := text
	if r.markdown {
		// WHY: 下線は単語の一部と数えるので、下線で強調した判定の語が通る
		judged = strings.ReplaceAll(text, "_", " ")
	}
	found = append(found, r.judged.FindAllString(judged, -1)...)
	for _, id := range ids {
		// WHY: 数字だけの id は本文のふつうの数と、見出しの字に含まれる id は必ず書く見出しと見分けられない
		if !r.id.MatchString(id) || strings.Contains(strings.Join(r.sections, "\n"), id) {
			continue
		}
		if regexp.MustCompile(`(^|[^0-9A-Za-z_-])` + regexp.QuoteMeta(id) + `($|[^0-9A-Za-z_-])`).MatchString(text) {
			found = append(found, id)
		}
	}
	slices.Sort(found)
	found = slices.Compact(found)
	problems := make([]string, 0, len(found))
	for _, f := range found {
		problems = append(problems, r.say(message.New("本文に %q がある。手元の場所・ハッシュ・判定の語・要求の id は書かず、読み手に分かる言葉に置き換える",
			"The description contains %q. Do not write local paths, hashes, verdict words or request ids. Use words the reader understands", f)))
	}
	return problems
}

type Left struct {
	result.Finding
	Rebutted bool
	Why      string
}

func LeftFindings(entries []domain.Entry, lane string) []string {
	left := LeftOf(entries, lane)
	out := make([]string, 0, len(left))
	for _, f := range left {
		line := fmt.Sprintf("%s（深刻度 %s）: %s", f.Location, f.Weight(), f.Text)
		if f.Rebutted {
			line += "（実装はこの指摘を退けた。理由: " + f.Why + "）"
		}
		out = append(out, strings.ReplaceAll(line, "\n", " "))
	}
	return out
}

func LeftOf(entries []domain.Entry, lane string) []Left {
	known := map[string]result.Finding{}
	rebutted := map[result.Finding]string{}
	var order []result.Finding
	var last []result.Finding
	for _, e := range entries {
		r, ok := result.Decode(e.StepResult())
		if !ok || e.Kind() != domain.RunEnded || e.Lane() != lane && !strings.HasPrefix(e.Lane(), lane+"/") {
			continue
		}
		if r.Review != nil && e.Lane() == lane {
			last = r.Review.Findings
			for _, f := range last {
				known[f.ID] = f
			}
		}
		if r.Implement == nil {
			continue
		}
		for _, reply := range r.Implement.Replies {
			if f, found := known[reply.Finding]; found && reply.Action == guardRebutted {
				if _, again := rebutted[f]; !again {
					order = append(order, f)
				}
				rebutted[f] = reply.Evidence
			}
		}
	}
	all := slices.Clone(last)
	for _, f := range order {
		if !slices.Contains(last, f) {
			all = append(all, f)
		}
	}
	out := make([]Left, 0, len(all))
	for _, f := range all {
		why, found := rebutted[f]
		out = append(out, Left{Finding: f, Rebutted: found, Why: why})
	}
	return out
}

// WHY: 全部満たすとは言えない返答の本文は、次の試行で書き直すので読まない
func (w *work) pullBodyProblems(a *result.Accept) []string {
	a.PullBodyText = ""
	if a.PullBody == "" || slices.ContainsFunc(a.Criteria, func(c result.CriterionVerdict) bool { return c.Verdict != "met" }) {
		return nil
	}
	text, err := w.d.Document(a.PullBody)
	if err != nil {
		return []string{message.New("accept.pull_body の場所 %s に本文が無い（この場所に Markdown を書いてから返す）",
			"There is no description at %s, the path in accept.pull_body (write the Markdown there before you reply)", a.PullBody).In(w.d.Language)}
	}
	var ids []string
	for _, e := range w.entries {
		if r, _ := result.Decode(e.StepResult()); r != nil && r.Intake != nil && e.Lane() == progress.RoundLane(w.o.Round) {
			ids = nil
			for _, q := range r.Intake.Requests {
				if q.Verdict == "adopt" && q.Theme == w.o.Theme {
					ids = append(ids, q.ID)
				}
			}
		}
	}
	left := len(LeftOf(w.entries, progress.ThemeLane(w.o.Round, w.o.Theme)))
	a.PullBodyText = text
	check := PullBodyProblems
	if w.d.Language == message.English {
		check = EnglishPullBodyProblems
	}
	return check(text, left, ids, func(doc string) bool { return w.d.Worktree.Committed(w.o.Cwd, doc) })
}
