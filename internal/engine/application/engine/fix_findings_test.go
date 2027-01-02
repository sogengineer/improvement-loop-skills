//declscope:core

package engine

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func fixLow(location string) result.Finding {
	return result.Finding{ID: "f1", Severity: "low", Location: location, Text: "軽い穴", Evidence: "証拠"}
}

// WHY: reviews は古い順で、最後が今回のレビュー。逆に渡すと続きの数え方を取り違える
func fixEntries(t *testing.T, reviews ...[]result.Finding) []domain.Entry {
	t.Helper()
	out := make([]domain.Entry, 0, len(reviews))
	for i, found := range reviews {
		out = append(out, returnedReview(t, domain.Instant(i+1), movedThemeLane, domain.GateBack, found...))
	}
	return out
}

func TestANamedLowIsCountedAsMediumAndWrittenInTheFixBrief(t *testing.T) {
	named := fixLow("a.go:1")
	named.Criterion = "c1"
	blank := fixLow("b.go:1")
	blank.Criterion = "  "
	got := factsOf(domain.StepReview, &result.Step{Review: &result.Review{Findings: []result.Finding{named, blank}}}, 0)
	if want := step.NewReviewFacts(0, 1).WithNamed(1); !reflect.DeepEqual(got, want) {
		t.Errorf("事実 %+v（%+v のはず）", got, want)
	}
	brief := returnedFix(fixEntries(t, []result.Finding{named, blank}))
	if want := reviewFixTask + "\n- f1（medium）a.go:1: 軽い穴\n  証拠: 証拠\n  満たさない受け入れの条件: c1"; brief != want {
		t.Errorf("依頼文 %q（%q のはず）", brief, want)
	}
}

func TestOnlyALowThatKeepsComingOnTheSameFileIsHandedToTheFix(t *testing.T) {
	one := func(location string) []result.Finding { return []result.Finding{fixLow(location)} }
	other := []result.Finding{{Severity: "high", Location: "a.go:1", Text: "別の穴"}}
	for name, c := range map[string]struct {
		reviews [][]result.Finding
		streak  int
	}{
		"1回だけ":         {[][]result.Finding{one("a.go:1")}, 0},
		"2回":           {[][]result.Finding{one("a.go:1"), one("a.go:1")}, 2},
		"3回":           {[][]result.Finding{one("a.go:1"), one("a.go:1"), one("a.go:1")}, 3},
		"途切れた":         {[][]result.Finding{one("a.go:1"), other, one("a.go:1")}, 0},
		"途切れた後の2回":     {[][]result.Finding{one("a.go:1"), other, one("a.go:1"), one("a.go:1")}, 2},
		"間のレビューに指摘が無い": {[][]result.Finding{one("a.go:1"), nil, one("a.go:1")}, 0},
		"行のずれ":         {[][]result.Finding{one("pkg/a.go:10"), one("pkg/a.go:42-50")}, 2},
		"複数の場所の1つが重なる": {[][]result.Finding{one("x.go:1・a.go:3"), one("a.go:9、y.go")}, 2},
		"別のファイル":       {[][]result.Finding{one("a.go:1"), one("b.go:1")}, 0},
		"別のファイルを継がない":  {[][]result.Finding{one("a.go:1"), one("b.go:2"), one("a.go:3・b.go:3")}, 2},
		"ファイルの無い同じ字":   {[][]result.Finding{one("依頼文の見出し"), one("依頼文の見出し")}, 2},
		"場所が空":         {[][]result.Finding{one(""), one("")}, 0},
	} {
		entries := fixEntries(t, c.reviews...)
		got := FixFindings(entries, movedThemeLane)
		if c.streak == 0 && len(got) != 0 || c.streak > 0 && (len(got) != 1 || got[0].Streak != c.streak) {
			t.Errorf("%s: %+v（続き %d のはず）", name, got, c.streak)
		}
		brief := returnedFix(entries)
		if said := strings.Contains(brief, "（low。同じファイルへの低の指摘が "); said != (c.streak > 0) {
			t.Errorf("%s の依頼文: %q", name, brief)
		}
	}
	if brief := returnedFix(fixEntries(t, one("a.go:1"), one("a.go:2"), one("a.go:3"))); !strings.Contains(brief, "- f1（low。同じファイルへの低の指摘が 3 回続いた）a.go:3: 軽い穴\n  証拠: 証拠") {
		t.Errorf("続いた回数の行: %q", brief)
	}
}

func TestTheStreakIsTheLongestRunOfOneFile(t *testing.T) {
	files := []string{"a.go", "b.go", "c.go"}
	rapid.Check(t, func(rt *rapid.T) {
		set := rapid.SliceOfNDistinct(rapid.SampledFrom(files), 1, len(files), rapid.ID[string])
		sets := rapid.SliceOfN(set, 1, 6).Draw(rt, "回")
		reviews := make([][]result.Finding, len(sets))
		for i, s := range sets {
			reviews[i] = []result.Finding{fixLow(strings.Join(s, "・"))}
		}
		want := 0
		for _, file := range sets[len(sets)-1] {
			run := 0
			for _, s := range sets {
				if run++; !slices.Contains(s, file) {
					run = 0
				}
			}
			want = max(want, run)
		}
		if want < 2 {
			want = 0
		}
		got := 0
		if list := FixFindings(fixEntries(t, reviews...), movedThemeLane); len(list) > 0 {
			got = list[0].Streak
		}
		if got != want {
			rt.Fatalf("続き %d（%d のはず）: %v", got, want, sets)
		}
	})
}
