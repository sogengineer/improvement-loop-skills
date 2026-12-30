//declscope:core

package wrap

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const englishGood = `## What this PR is about

- The export keeps the header row.

<details><summary>Background and approach</summary>

The header was dropped when the list was empty.

</details>

<details><summary>What changes and what stays the same</summary>

- The header is always written.

</details>

## What to look at in review

There is nothing in particular. The change is small.

## How it was checked

The export of an empty list was opened and the header was there.

## Findings left open

- The name of the file is still long.`

func englishProblems(body string) string {
	return strings.Join(EnglishPullBodyProblems(body, 1, nil, func(string) bool { return true }), "\n")
}

// WHY: 上限の境目の試験に使うので、数え方は検査と同じにする
func shownOutside(body string) (lines, runes int) {
	folded := 0
	for _, line := range strings.Split(body, "\n") {
		folded += strings.Count(line, "<details")
		if folded == 0 && strings.TrimSpace(line) != "" {
			lines, runes = lines+1, runes+utf8.RuneCountInString(line)
		}
		folded -= strings.Count(line, "</details>")
	}
	return lines, runes
}

func TestAnEnglishPullBodyNeedsEveryHeadingAndSomethingToSay(t *testing.T) {
	if got := englishProblems(englishGood); got != "" {
		t.Fatalf("良い本文を断った: %s", got)
	}
	for _, mark := range englishBody.sections {
		if got := englishProblems(strings.Replace(englishGood, mark, "Other", 1)); !strings.Contains(got, "The section "+mark+" is missing") {
			t.Errorf("%q を欠いた本文: %q", mark, got)
		}
	}
	for _, nothing := range []string{"None", "none.", "NONE", "- None"} {
		body := strings.Replace(englishGood, "There is nothing in particular. The change is small.", nothing, 1)
		if got := englishProblems(body); !strings.Contains(got, "The section ## What to look at in review is empty") {
			t.Errorf("%q だけの節: %q", nothing, got)
		}
	}
	japanese := strings.Join(goodPullBody(t), "\n")
	if got := englishProblems(japanese); !strings.Contains(got, "The section ## What this PR is about is missing") {
		t.Errorf("日本語の見出しの本文: %q", got)
	}
}

func TestAHeadingThatIsNotShownDoesNotCount(t *testing.T) {
	const mark = "## How it was checked"
	for _, hidden := range []string{
		"```\n" + mark + "\n```", "~~~\n" + mark + "\n~~~", "````\n```\n" + mark + "\n````", "<!--\n" + mark + "\n-->", "    " + mark,
	} {
		if got := englishProblems(strings.Replace(englishGood, mark, hidden, 1)); !strings.Contains(got, "The section "+mark+" is missing") {
			t.Errorf("%q を受けた: %q", hidden, got)
		}
	}
	if got := englishProblems(strings.Replace(englishGood, "The export of", "```\nmake test\n```\n\nThe export of", 1)); got != "" {
		t.Errorf("囲みのある本文を断った: %q", got)
	}
}

func TestAnEnglishPullBodyHasALongerLimitAndTheSameLineLimit(t *testing.T) {
	lines, runes := shownOutside(englishGood)
	for extra, refused := range map[int]bool{4000 - runes: false, 4001 - runes: true} {
		if got := englishProblems(englishGood + strings.Repeat("a", extra)); strings.Contains(got, "Outside the folds") != refused {
			t.Errorf("外が %d 字: %q", runes+extra, got)
		}
	}
	for extra, refused := range map[int]bool{30 - lines: false, 31 - lines: true} {
		if got := englishProblems(englishGood + strings.Repeat("\n- x", extra)); strings.Contains(got, "Outside the folds") != refused {
			t.Errorf("外が %d 行: %q", lines+extra, got)
		}
	}
}

func TestWritingAboutFoldingDoesNotHideLinesFromTheLimit(t *testing.T) {
	for _, about := range []string{"Use `<details>` for long examples.", "```\n<details>\n```", "Close it with `</details>`."} {
		body := englishGood + "\n" + about + strings.Repeat("\n- visible", 31)
		if got := englishProblems(body); !strings.Contains(got, "Outside the folds") {
			t.Errorf("%q の後の行を数えない: %q", about, got)
		}
	}
}

func TestAnEnglishPullBodyAllowsTheWordMetButNotTheOtherVerdictWords(t *testing.T) {
	if got := englishProblems(englishGood + " We met the goal."); got != "" {
		t.Errorf("met を含む本文: %q", got)
	}
	for _, word := range []string{"unmet", "unverifiable"} {
		for _, at := range []string{"The header is always written.", "The name of the file"} {
			if got := englishProblems(strings.Replace(englishGood, at, at+" "+word, 1)); !strings.Contains(got, word) {
				t.Errorf("%q を含む本文を受けた", word)
			}
		}
	}
}

func TestAnEnglishPullBodyRefusesNoneAndVerdictWordsDressedInMarkdown(t *testing.T) {
	const said = "There is nothing in particular. The change is small."
	for _, nothing := range []string{"1. None.", "2) none", "_None_", "**None**.", "- _None._", "> `None`", "- None.\n- None."} {
		if got := englishProblems(strings.Replace(englishGood, said, nothing, 1)); !strings.Contains(got, "The section ## What to look at in review is empty") {
			t.Errorf("%q だけの節: %q", nothing, got)
		}
	}
	for _, word := range []string{"_unmet_", "__unverifiable__", "**Unmet**"} {
		if got := englishProblems(strings.Replace(englishGood, said, "The result was "+word+".", 1)); !strings.Contains(got, "The description contains") {
			t.Errorf("%q を含む本文を受けた: %q", word, got)
		}
	}
}

func TestAnEnglishPullBodyMayUseIdsThatAreOrdinaryWords(t *testing.T) {
	body := englishGood + " We met request-1a in dark-mode."
	check := func(body string, ids ...string) string {
		return strings.Join(EnglishPullBodyProblems(body, 1, ids, func(string) bool { return true }), "\n")
	}
	if got := check(body, "export", "header", "dark-mode", "42"); got != "" {
		t.Errorf("普通の語になりうる id を断った: %q", got)
	}
	for _, id := range []string{"request-1a", "r1", "2b"} {
		if got := check(englishGood+" See "+id+".", "export", id); !strings.Contains(got, id) || strings.Contains(got, "export") {
			t.Errorf("数字の混ざる id %q の断り: %q", id, got)
		}
	}
}

func TestASectionThatSaysNothingIsFoundEvenWhenTheFoldClosesOnTheSameLine(t *testing.T) {
	for _, nothing := range []string{"None</details>", "None.  </details>", "</details>"} {
		body := strings.Replace(englishGood, "- The header is always written.\n\n</details>", nothing, 1)
		if got := englishProblems(body); !strings.Contains(got, "The section <summary>What changes and what stays the same</summary> is empty") {
			t.Errorf("%q だけの節: %q", nothing, got)
		}
	}
	body := strings.Replace(englishGood, "- The header is always written.\n\n</details>", "- The header is always written.</details>", 1)
	if got := englishProblems(body); got != "" {
		t.Errorf("同じ行で閉じた節を断った: %q", got)
	}
}

func TestTheJapaneseCheckStillReadsATextThatEndsWithTheFoldAsSaid(t *testing.T) {
	head, rest, _ := strings.Cut(strings.Join(goodPullBody(t), "\n"), "<summary>背景と直し方</summary>")
	_, tail, _ := strings.Cut(rest, "</details>")
	for said, empty := range map[string]bool{"なし</details>": false, "なし\n</details>": true, "</details>": true} {
		body := head + "<summary>背景と直し方</summary>\n" + said + tail
		got := strings.Join(PullBodyProblems(body, 2, nil, func(string) bool { return true }), "\n")
		want := ""
		if empty {
			want = "節 <summary>背景と直し方</summary> が空か「なし」だけ。書くことが無ければ、無いことと理由を文で書く"
		}
		if got != want {
			t.Errorf("%q の判定 %q（期待 %q）", said, got, want)
		}
	}
}

func TestEveryReasonAnEnglishPullBodyIsRefusedIsInEnglish(t *testing.T) {
	ordered := strings.Replace(strings.Replace(englishGood, "## How it was checked", "@", 1), "## What to look at in review", "## How it was checked", 1)
	for name, body := range map[string]string{
		"節が無い":      "nothing here",
		"順が違う":      strings.Replace(ordered, "@", "## What to look at in review", 1),
		"節が空":       strings.Replace(englishGood, "There is nothing in particular. The change is small.", "None", 1),
		"箇条が足りない":   strings.Replace(englishGood, "- The name of the file is still long.", "One is left.", 1),
		"書かない物":     englishGood + " unmet /tmp/x 0a1b2c3 request-1",
		"無い文書":      englishGood + " See docs/none.md",
		"外が長い":      englishGood + strings.Repeat("\n- x", 31),
		"本文のファイル無し": "",
	} {
		w := &work{d: Deps{Language: message.English, Worktree: &fakeWorktree{}, Document: func(string) (string, error) {
			if body == "" {
				return "", errors.New("x")
			}
			return body, nil
		}}, entries: []domain.Entry{highReview(t, 5)}, o: orderFor(domain.StepAccept)}
		got := w.pullBodyProblems(&result.Accept{PullBody: "body.md", Criteria: []result.CriterionVerdict{{Verdict: "met"}}})
		t.Logf("%s: %q", name, got)
		languageInEnglish(t, name, strings.Join(got, "\n"))
	}
}

func TestTheLanguageOfTheLoopChoosesThePullBodyCheck(t *testing.T) {
	japanese := strings.Join(goodPullBody(t), "\n")
	for language, body := range map[message.Language]string{message.English: englishGood, message.Japanese: japanese, "": japanese} {
		w := &work{d: Deps{Language: language, Worktree: &fakeWorktree{}, Document: func(string) (string, error) { return body, nil }}}
		got := w.pullBodyProblems(&result.Accept{PullBody: "body.md", Criteria: []result.CriterionVerdict{{Verdict: "met"}}})
		if slices.ContainsFunc(got, func(p string) bool {
			return strings.Contains(p, "が無い。見本の節") || strings.Contains(p, "is missing. Write the sections")
		}) {
			t.Errorf("%q の本文の検査: %q", language, got)
		}
	}
}
