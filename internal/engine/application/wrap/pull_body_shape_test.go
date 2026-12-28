//declscope:core

package wrap

import (
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func TestAnIDInsideASectionHeadingDoesNotRefuseTheHeading(t *testing.T) {
	body := strings.Join(goodPullBody(t), "\n")
	for _, id := range []string{"PR", "summary"} {
		if got := PullBodyProblems(body, 2, []string{id}, func(string) bool { return true }); len(got) != 0 {
			t.Errorf("id %s: %q", id, got)
		}
	}
}

func TestAnyLayoutOfThePullBodySectionsIsJudgedWithoutPanic(t *testing.T) {
	joined := strings.Join(goodPullBody(t), "\n")
	one := strings.Replace(joined, "</details>\n\n<details><summary>何が変わり", "</details><details><summary>何が変わり", 1)
	one = strings.Replace(one, "<summary>背景と直し方</summary>", "<summary>背景と直し方</summary><summary>何が変わり、何が変わらないか</summary>", 1)
	if got := strings.Join(pullProblems(strings.Split(one, "\n")), "\n"); !strings.Contains(got, "節ごとに行を分け") {
		t.Errorf("同じ行の畳む欄: %q", got)
	}
	parts := append([]string{"<details>", "</details>", "ふつうの行", "- 箇条", ""}, pullBodySections...)
	rapid.Check(t, func(rt *rapid.T) {
		drawn := rapid.SliceOfN(rapid.SampledFrom(parts), 0, 30).Draw(rt, "parts")
		body := make([]string, 0, len(drawn))
		for _, p := range drawn {
			if rapid.Bool().Draw(rt, "newline") {
				p += "\n"
			}
			body = append(body, p)
		}
		pullProblems(strings.Split(strings.Join(body, ""), "\n"))
	})
}
