//declscope:core

package wrap

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestLedgerPStart03(t *testing.T) {
	t.Log("P-START-03")
	rapid.Check(t, func(rt *rapid.T) {
		var entries []domain.Entry
		r := newRig(nil, nil, nil)
		r.wt.history, r.wt.touched = []string{"base"}, map[string]string{}
		r.deps.Entries = func() ([]domain.Entry, error) { return entries, nil }
		var made, files []string
		run := domain.NewRun(domain.StepImplement, domain.NewTarget("t", ""), 1)
		attempts := int64(rapid.IntRange(2, 8).Draw(rt, "attempts"))
		for token := int64(1); token <= attempts; token++ {
			r.wt.takeIns = rapid.IntRange(0, 1).Draw(rt, "takeIn")
			commits, refused := rapid.IntRange(0, 2).Draw(rt, "commits"), rapid.Bool().Draw(rt, "refused")
			r.ag.onRun = func() {
				for i := 0; i < commits; i++ {
					c, file := fmt.Sprintf("c%d-%d", token, i), fmt.Sprintf("f%d.go", rapid.IntRange(0, 3).Draw(rt, "file"))
					r.wt.history, r.wt.touched[c], made = append(r.wt.history, c), file, append(made, c)
					if !slices.Contains(files, file) {
						files = append(files, file)
					}
				}
			}
			r.deps.CheckReply = func(domain.StepID, string) (*result.Step, []string) {
				if refused {
					return nil, []string{"implement.handoff.notes は 400 字まで"}
				}
				return &result.Step{Implement: &result.Implement{}}, nil
			}
			o := orderFor(domain.StepImplement)
			o.Token, o.ResultPath = token, fmt.Sprintf("/out/%d", token)
			if err := Run(context.Background(), r.deps, o); err != nil {
				rt.Fatalf("Run: %v", err)
			}
			stamp := domain.NewStamp(domain.Instant(token), 1, "r1/t", token)
			if refused {
				entries = append(entries, domain.NewReapedEntry(stamp, run, domain.ReplyRefused, false))
				continue
			}
			impl := r.out.wrote[o.ResultPath].Result.Implement
			if !slices.Equal(impl.Commits, made) || !slices.Equal(impl.Files, files) {
				rt.Fatalf("試行 %d: コミット %v・ファイル %v（欲しいのは %v・%v）", token, impl.Commits, impl.Files, made, files)
			}
			ended, err := domain.NewJudgedEntry(stamp, run, domain.GatePass, false, "{}")
			if err != nil {
				rt.Fatal(err)
			}
			entries, made, files = append(entries, ended), nil, nil
		}
	})
}
