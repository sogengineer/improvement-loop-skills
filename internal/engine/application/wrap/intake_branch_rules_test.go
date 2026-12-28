//declscope:core

package wrap

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func intakeRig(branch string) *rig {
	return newRig(nil, &result.Step{Intake: &result.Intake{Requests: []result.Request{
		{ID: "a", Verdict: "adopt", Theme: "t", Branch: branch}, {ID: "b", Verdict: "defer"}}}}, nil)
}

// WHY: 前に使った名を選ぶと、古いブランチに積み、マージ済みの PR を自分の PR と読む
func TestAUsedBranchNameIsRefusedByName(t *testing.T) {
	for _, c := range []struct {
		where string
		use   func(*rig)
	}{
		{"手元のブランチ", func(r *rig) { r.wt.local = map[string]bool{"feature/add-x": true} }},
		{"origin のブランチ", func(r *rig) { r.wt.remote = map[string]bool{"feature/add-x": true} }},
		{"PR #9", func(r *rig) { r.pub.number, r.pub.state = 9, "closed" }},
	} {
		r := intakeRig("add-x")
		c.use(r)
		o := orderFor(domain.StepIntake)
		if err := Run(context.Background(), r.deps, o); err != nil {
			t.Fatal(err)
		}
		out := r.out.wrote[o.ResultPath]
		if got := strings.Join(out.Refusal, "\n"); out.Reason != domain.ReplyRefused || !strings.Contains(got, "add-x") || !strings.Contains(got, c.where) {
			t.Fatalf("%s: %+v", c.where, out)
		}
	}
}

func TestAFreshBranchNamePassesAndAFailedAskDoesNot(t *testing.T) {
	r, o := intakeRig("add-x"), orderFor(domain.StepIntake)
	if err := Run(context.Background(), r.deps, o); err != nil || r.out.wrote[o.ResultPath].Reason != domain.ReplyRecorded {
		t.Fatalf("%v %+v", err, r.out.wrote)
	}
	r = intakeRig("add-x")
	r.wt.askErr = errors.New("つながらない")
	if err := Run(context.Background(), r.deps, o); err == nil || len(r.out.wrote) != 0 {
		t.Fatalf("聞けないのに通した: %v %+v", err, r.out.wrote)
	}
}

func TestEveryTakeInNamesWhatItTookInWithoutABranchName(t *testing.T) {
	r := newRig(nil, &result.Step{Implement: &result.Implement{}}, nil)
	o := orderFor(domain.StepImplement)
	o.Slice = "s1"
	if err := Run(context.Background(), r.deps, o); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"/w<-main": "main を取り込んだ", "/w<-" + ThemeBranch(o): "テーマのブランチを取り込んだ",
		"/theme/" + ThemeBranch(o) + "<-" + SliceBranch(o): "スライス s1 を取り込んだ"}
	for key, message := range want {
		if r.wt.messages[key] != message {
			t.Fatalf("%s の文 %q（%q のはず）: %v", key, r.wt.messages[key], message, r.wt.messages)
		}
	}
}
