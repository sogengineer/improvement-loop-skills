//declscope:core

package wrap

import (
	"os"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func goodPullBody(t testing.TB) []string {
	raw, err := os.ReadFile("testdata/pull_body_good.md")
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(string(raw), "\n")
}

func pullProblems(lines []string) []string {
	return PullBodyProblems(strings.Join(lines, "\n"), 2, []string{"request-1", "7"}, func(doc string) bool { return doc == "docs/decisions.md" })
}

func TestAGoodPullBodyIsRefusedOnceAnyForbiddenTextIsMixedIn(t *testing.T) {
	good := goodPullBody(t)
	if problems := pullProblems(good); len(problems) != 0 {
		t.Fatalf("良い本文を断った: %q", problems)
	}
	rapid.Check(t, func(rt *rapid.T) {
		word := rapid.SampledFrom([]string{"/Users/a/b", "/home/a", "/private/tmp/x", "/tmp/x", "agent-reports", "agent-worktrees",
			"3f9a2c1", "4b825dc642cb6eb9a060e54bf8d69288fbee4904", "met", "unmet", "unverifiable", "request-1", "docs/none.md"}).Draw(rt, "word")
		at := rapid.IntRange(0, len(good)-1).Draw(rt, "line")
		lines := slices.Clone(good)
		lines[at] += " （" + word + "）"
		if !strings.Contains(strings.Join(pullProblems(lines), "\n"), word) && !strings.Contains(strings.Join(pullProblems(lines), "\n"), "畳む欄の外") {
			rt.Fatalf("%d 行目に %q を混ぜた本文を受けた", at, word)
		}
	})
}

func TestAGoodPullBodyIsRefusedOnceALeftFindingIsDropped(t *testing.T) {
	good := goodPullBody(t)
	from := slices.Index(good, pullBodyRemaining)
	var bullets []int
	for i := from; i < len(good); i++ {
		if strings.HasPrefix(good[i], "- ") {
			bullets = append(bullets, i)
		}
	}
	rapid.Check(t, func(rt *rapid.T) {
		at := rapid.SampledFrom(bullets).Draw(rt, "bullet")
		if problems := pullProblems(slices.Delete(slices.Clone(good), at, at+1)); len(problems) != 1 || !strings.Contains(problems[0], "残した指摘は 2 件") {
			rt.Fatalf("指摘を1件落とした本文: %q", problems)
		}
	})
}

func TestPullBodyShapeRefusals(t *testing.T) {
	good := strings.Join(goodPullBody(t), "\n")
	verified := good[strings.Index(good, "## 動作確認"):strings.Index(good, pullBodyRemaining)]
	for body, want := range map[string]string{
		strings.Replace(good, "## 動作確認", "## 確かめ", 1):                                     "節 ## 動作確認 が無い",
		strings.Replace(good, verified, "", 1) + "\n" + verified:                          "節の順が違う",
		strings.Replace(good, verified, "## 動作確認\n\nなし\n\n", 1):                           "節 ## 動作確認 が空か",
		strings.Replace(good, verified, verified+strings.Repeat("- 行\n", bodyLineMax), 1): "畳む欄の外",
	} {
		if got := strings.Join(pullProblems(strings.Split(body, "\n")), "\n"); !strings.Contains(got, want) {
			t.Errorf("%q が無い: %q", want, got)
		}
	}
}
