//declscope:core

package wrap

import (
	"context"
	"slices"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func startRig(t *testing.T) (*rig, *[]domain.Entry) {
	t.Helper()
	entries := []domain.Entry{}
	r := newRig(nil, &result.Step{Implement: &result.Implement{}}, nil)
	r.deps.Entries = func() ([]domain.Entry, error) { return entries, nil }
	r.wt.history, r.wt.touched = []string{"s0"}, map[string]string{}
	return r, &entries
}

func TestEngineTakeInMergesAreNotCountedAndRefusedAttemptFilesStay(t *testing.T) {
	r, entries := startRig(t)
	r.ag.onRun = func() { r.wt.history, r.wt.touched["c1"] = append(r.wt.history, "c1"), "a.go" }
	o := orderFor(domain.StepImplement)
	if err := Run(context.Background(), r.deps, o); err != nil {
		t.Fatal(err)
	}
	*entries = append(*entries, domain.NewReapedEntry(domain.NewStamp(4, 1, "r1/t", 4), domain.NewRun(domain.StepImplement, domain.NewTarget("t", ""), 1), domain.ReplyRefused, false))
	r.ag.onRun, r.wt.takeIns = nil, 1
	o.Token, o.ResultPath = 5, "/out/5"
	impl := mustRun(t, r, o).Result.Implement
	if !slices.Equal(impl.Commits, []string{"c1"}) || !slices.Equal(impl.Files, []string{"a.go"}) {
		t.Fatalf("数えたコミット %v・触ったファイル %v（欲しいのは [c1]・[a.go]）", impl.Commits, impl.Files)
	}
}
