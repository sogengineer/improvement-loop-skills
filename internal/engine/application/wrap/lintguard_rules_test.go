//declscope:core

package wrap

import (
	"errors"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestALintGuardCountsOnlyWhenTheRuleFiresBeforeAndPassesAfter(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		guarded, withTest, withLint := rapid.Bool().Draw(rt, "設定"), rapid.Bool().Draw(rt, "試験"), rapid.Bool().Draw(rt, "規則")
		draw := func(label string) []guardTrial {
			runs := make([]guardTrial, guardTries)
			for i := range runs {
				runs[i].passed = rapid.Bool().Draw(rt, label+"通る")
				if rapid.IntRange(0, 4).Draw(rt, label+"回せない") == 0 {
					runs[i].err = errors.New("規則 no-bad の名を出さずに落ちた")
				}
			}
			return runs
		}
		after, before := draw("後"), draw("前")
		reply := result.FindingReply{Finding: "f1", Action: "fixed", Evidence: "a.go"}
		if withTest {
			reply.Guard = &result.Guard{File: "a_test.go", Name: "TestA"}
		}
		if withLint {
			reply.Lint = &result.Lint{Rule: "no-bad", Files: []string{"rules/no-bad.js", "eslint.config.js"}}
		}
		r := guardRig(t, guarded, []result.FindingReply{reply})
		seen := map[string]int{}
		r.chk.lint = func(commit, over string, l result.Lint, _ int) (bool, error) {
			runs := map[string][]guardTrial{"head0": after, "rev-c1^": before}[commit]
			if over != "head0" || l.Rule != "no-bad" || runs == nil {
				rt.Fatalf("知らない中身で回した: %s %s %+v", commit, over, l)
			}
			got := runs[seen[commit]%guardTries]
			seen[commit]++
			return got.passed, got.err
		}
		refused := mustRun(t, r, orderFor(domain.StepImplement)).Result.Implement.GuardRefused
		lintOK := true
		for i := 0; i < guardTries; i++ {
			lintOK = lintOK && after[i].err == nil && after[i].passed && before[i].err == nil && !before[i].passed
		}
		want := guarded && (!withTest && !withLint || withLint && !lintOK)
		if (len(refused) > 0) != want {
			rt.Fatalf("設定 %v 試験 %v 規則 %v 後 %+v 前 %+v で受けなかった訳 %q", guarded, withTest, withLint, after, before, refused)
		}
		if want && withLint && !strings.HasPrefix(refused[0], "f1: lint の規則 no-bad: ") {
			rt.Fatalf("規則の名の無い訳: %q", refused)
		}
		if (!guarded || !withLint) && len(r.chk.linted) > 0 || !guarded && len(r.chk.guarded) > 0 {
			rt.Fatalf("回さないはずの物を回した: lint %v 試験 %v", r.chk.linted, r.chk.guarded)
		}
	})
}

func TestBothGuardsLeaveTheirOwnReasons(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		testOK, lintOK := rapid.Bool().Draw(rt, "試験が守る"), rapid.Bool().Draw(rt, "規則が守る")
		reply := result.FindingReply{Finding: "f1", Action: "fixed", Evidence: "a.go", Guard: &result.Guard{File: "a_test.go", Name: "TestA"},
			Lint: &result.Lint{Rule: "no-bad", Files: []string{"eslint.config.js"}}}
		r := guardRig(t, true, []result.FindingReply{reply})
		r.chk.guard = func(commit, _ string, _ result.Guard, _ int) (bool, error) { return commit == "head0" || !testOK, nil }
		r.chk.lint = func(commit, _ string, _ result.Lint, _ int) (bool, error) { return commit == "head0" || !lintOK, nil }
		refused := strings.Join(mustRun(t, r, orderFor(domain.StepImplement)).Result.Implement.GuardRefused, "\n")
		if strings.Contains(refused, "f1: 直す前の中身でも通る") == testOK || strings.Contains(refused, "f1: lint の規則 no-bad: ") == lintOK {
			rt.Fatalf("試験 %v 規則 %v で受けなかった訳 %q", testOK, lintOK, refused)
		}
	})
}
