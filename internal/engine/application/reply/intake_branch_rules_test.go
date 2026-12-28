//declscope:core

package reply

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func branchRow(id, theme, branch string) map[string]any {
	row := map[string]any{"id": id, "title": "t", "source": "ai", "score": 1, "verdict": "adopt", "theme": theme, "why": "w"}
	if branch != "" {
		row["branch"] = branch
	}
	return row
}

func branchProblems(t *rapid.T, rows ...map[string]any) string {
	raw, err := json.Marshal(map[string]any{"intake": map[string]any{"requests": rows}})
	if err != nil {
		t.Fatal(err)
	}
	_, problems := Check(domain.StepIntake, fenced(string(raw)))
	return strings.Join(problems, "\n")
}

// WHY: 実装の正規表現を写すと、実装の誤りを試験が見逃す
func wellFormedBranch(s string) bool {
	words := strings.Split(s, "-")
	if len(s) > 50 || len(words) < 2 || len(words) > 6 || !regexp.MustCompile(`^[a-z]`).MatchString(s) {
		return false
	}
	for _, w := range words {
		if !regexp.MustCompile(`^[a-z0-9]+$`).MatchString(w) {
			return false
		}
	}
	return true
}

func TestAnAdoptedBranchHasTheShapeOfAPullName(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		branch := rapid.OneOf(
			rapid.StringMatching(`[a-z0-9]{1,12}(-[a-z0-9]{1,12}){0,7}`),
			rapid.StringMatching(`[a-z]{8,12}(-[a-z0-9]{8,12}){4,5}`),
			rapid.StringMatching(`[a-zA-Z0-9_/ .-]{1,60}`),
		).Draw(t, "branch")
		got := branchProblems(t, branchRow("r", "u", branch))
		if ok := got == ""; ok != wellFormedBranch(branch) {
			t.Fatalf("%q: 通った=%v %s", branch, ok, got)
		}
	})
}

func TestAThemeHasOneBranchAndTwoThemesHaveTwo(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		var rows []map[string]any
		themes, names := []string{}, []string{}
		for i, n := 0, rapid.IntRange(1, 4).Draw(t, "n"); i < n; i++ {
			theme := rapid.SampledFrom([]string{"u", "v"}).Draw(t, "theme")
			name := rapid.SampledFrom([]string{"add-a", "add-b", "add-c"}).Draw(t, "name")
			themes, names = append(themes, theme), append(names, name)
			rows = append(rows, branchRow(fmt.Sprint(i), theme, name))
		}
		want := true
		for i := range themes {
			for j := range themes {
				want = want && (themes[i] == themes[j]) == (names[i] == names[j])
			}
		}
		if got := branchProblems(t, rows...); (got == "") != want {
			t.Fatalf("%v %v: %s", themes, names, got)
		}
	})
}

func TestAnAdoptedRequestNeedsABranchAndADeferredOneDoesNot(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		if got := branchProblems(t, branchRow("r", "u", "")); !strings.Contains(got, "branch が要る") {
			t.Fatal(got)
		}
		row := branchRow("r", "u", "")
		delete(row, "theme")
		row["verdict"], row["reconsider_when"] = "defer", "後"
		if got := branchProblems(t, row); got != "" {
			t.Fatal(got)
		}
	})
}

func TestAnAdoptedRequestSaysWhyAndALongOneIsNotRefused(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		why := strings.Repeat("な", rapid.IntRange(0, 420).Draw(t, "n"))
		row := branchRow("r", "u", "add-a")
		row["why"] = why
		if got := branchProblems(t, row); (got == "") != (why != "") {
			t.Fatalf("%d 字: %s", len([]rune(why)), got)
		}
		delete(row, "why")
		row["verdict"], row["reconsider_when"] = "defer", "後"
		if got := branchProblems(t, row); got != "" {
			t.Fatal(got)
		}
	})
}
