//declscope:core

package wrap

import (
	"errors"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func roomRig(reply *result.Step, limits []result.Limit, failure error) (*rig, *int) {
	r := newRig(nil, reply, nil)
	f := &fakeRoom{limits: limits, failure: failure}
	r.deps.Room = f
	return r, &f.calls
}

func roomReply(growth ...result.Growth) *result.Step {
	return &result.Step{Design: &result.Design{Growth: growth}}
}

func TestTheMeasuredRoomIsGivenToTheBriefAndKeptInTheResult(t *testing.T) {
	limits := []result.Limit{{ID: "lines", Label: "行数", Value: 1, Limit: 10}}
	r, calls := roomRig(roomReply(result.Growth{ID: "lines", Amount: 3}), limits, nil)
	var given *result.Room
	r.deps.RenderBrief = func(_ domain.StepID, in BriefInputs) (string, error) {
		given = in.Room
		return "依頼文", nil
	}
	got := mustRun(t, r, orderFor(domain.StepDesign))
	d := got.Result.Design
	if *calls != 1 || given == nil || len(given.Limits) != 1 || d.Room != given || len(d.Growth) != 1 || got.Reason != domain.ReplyRecorded {
		t.Fatalf("%d %+v %+v", *calls, given, got)
	}
}

func TestADesignWithoutGrowthOrWithAnUnknownLimitIsSentBack(t *testing.T) {
	limits := []result.Limit{{ID: "lines", Label: "行数", Value: 1, Limit: 10}}
	for name, c := range map[string]struct {
		design *result.Step
		want   string
	}{
		"欄が無い":    {&result.Step{Design: &result.Design{}}, "design.growth が無い"},
		"知らない id": {roomReply(result.Growth{ID: "other", Amount: 1}), "上限の id に無い"},
		"負の数":     {roomReply(result.Growth{ID: "lines", Amount: -1}), "0以上"},
		"空の並び":    {&result.Step{Design: &result.Design{Growth: []result.Growth{}}}, ""},
	} {
		r, _ := roomRig(c.design, limits, nil)
		got := mustRun(t, r, orderFor(domain.StepDesign))
		refused := got.Reason == domain.ReplyRefused
		if refused != (c.want != "") || refused && !strings.Contains(strings.Join(got.Refusal, " "), c.want) {
			t.Errorf("%s: %s %v", name, got.Reason, got.Refusal)
		}
	}
}

func TestARoomThatCannotBeMeasuredGoesOnAndKeepsTheReason(t *testing.T) {
	r, _ := roomRig(roomReply(result.Growth{ID: "x", Amount: 1}), nil, errors.New("起こせない"))
	got := mustRun(t, r, orderFor(domain.StepDesign))
	d := got.Result.Design
	if got.Reason != domain.ReplyRecorded || d.Room == nil || d.Room.Skipped != "起こせない" || d.Growth != nil {
		t.Fatalf("%s %+v", got.Reason, d)
	}
}

func TestTheRoomIsNotMeasuredOutsideTheDesignStep(t *testing.T) {
	r, calls := roomRig(&result.Step{Implement: &result.Implement{}}, nil, nil)
	r.wt.commits, r.wt.files = []string{"c1"}, []string{"a.go"}
	mustRun(t, r, orderFor(domain.StepImplement))
	if *calls != 0 {
		t.Errorf("実装で %d 回測った", *calls)
	}
}
