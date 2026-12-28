//declscope:core

package step_test

import (
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: フォルダの宣言を深さ2より深くするなら、ここの深さも増やさないと重なりを見逃す
func declaredFiles() []string {
	names := []string{"a", "ab", "b"}
	out := append([]string(nil), names...)
	for from := 0; from < 3+9; from++ {
		for _, n := range names {
			out = append(out, out[from]+"/"+n)
		}
	}
	return out
}

var declaredStray = []string{"/", "./", "../", "a/../", "a/./", "./a/", "/a/", "a//", ""}

// WHY: Covers と同じ数え方にすると誤りも同じになって見逃すので、名の並びで比べる
func declaredHolds(declared []string, file string) bool {
	return slices.ContainsFunc(declared, func(d string) bool {
		folder, isFolder := strings.CutSuffix(d, "/")
		want, got := strings.Split(folder, "/"), strings.Split(file, "/")
		if !isFolder {
			return slices.Equal(want, got)
		}
		return len(got) > len(want) && slices.Equal(want, got[:len(want)])
	})
}

func declaredDraw(r *rapid.T, label string) []string {
	files := declaredFiles()
	folders := make([]string, 0, 3+9)
	for _, f := range files[:3+9] {
		folders = append(folders, f+"/")
	}
	return rapid.SliceOfN(rapid.OneOf(rapid.SampledFrom(files), rapid.SampledFrom(folders), rapid.SampledFrom(declaredStray)), 1, 3).Draw(r, label)
}

func TestLedgerPSlice15(t *testing.T) {
	t.Log("P-SLICE-15")
	files := declaredFiles()
	rapid.Check(t, func(r *rapid.T) {
		a, b := declaredDraw(r, "a"), declaredDraw(r, "b")
		plan := []progress.Slice{progress.NewSlice("a", nil, a), progress.NewSlice("b", nil, b)}
		p := progress.FoldWith(judgeEntries(), func(e domain.Entry) progress.Reading {
			switch e.Run().Step() {
			case domain.StepIntake:
				return progress.NewIntakeReading([]progress.Adopted{progress.NewAdopted("t", "ai")})
			case domain.StepDesign:
				return progress.NewDesignReading(plan, []string{"c1"})
			}
			return progress.Reading{}
		})
		touched := rapid.SliceOfN(rapid.SampledFrom(files), 1, 3).Draw(r, "touched")
		inside := !slices.ContainsFunc(touched, func(f string) bool { return !declaredHolds(a, f) })
		got := step.Judge(judgeRun(domain.StepImplement, "a"), p, step.NewImplementFacts(1, touched, true, 0, false))
		if (got.Decision() == domain.GatePass) != inside {
			r.Fatalf("宣言 %q・触った %q で %s（%s）", a, touched, got.Decision(), got.Why())
		}
		shared := slices.ContainsFunc(files, func(f string) bool { return declaredHolds(a, f) && declaredHolds(b, f) })
		stray := slices.ContainsFunc(append(append([]string(nil), a...), b...), func(d string) bool { return slices.Contains(declaredStray, d) })
		got = step.Judge(judgeRun(domain.StepDesign, ""), judgeProgress(judgeEntries()[:2], false), step.NewDesignFacts(nil, 0, plan, false))
		if passed := got.Decision() == domain.GatePass; passed && shared || !passed && !shared && !stray {
			r.Fatalf("並列スライスの宣言 %q と %q で %s（%s）", a, b, got.Decision(), got.Why())
		}
	})
}
