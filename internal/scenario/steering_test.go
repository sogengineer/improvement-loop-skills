//go:build unix

//declscope:namespace real

package scenario

import (
	"slices"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/scenario/script"
)

func TestScenarioRealSteeringDuringASliceIsTakenBeforeThePull(t *testing.T) {
	t.Parallel()
	const text = "保存の間も画面を操作できるようにする"
	w := realWorld(t)
	sys, slice := w.sys.(realSystem), flowThemeLane+"/s1"
	w.script.Rules = append(w.script.Rules, script.Rule{Step: string(domain.StepImplement), Lane: slice, Do: script.DoAsk, On: []int{1}})
	w.saveScript()
	w.startRunner(false)
	w.until("最初のスライスが答え待ちになる", realLimit, func() bool { return w.laneState(slice) == "awaiting_answer" })
	sys.run(w, "steer", "--config", sys.config, "--lane", flowThemeLane, "--text", text)
	if got := w.laneState(slice); got != "awaiting_answer" {
		t.Fatalf("指定で答え待ちが解けた: %s", got)
	}
	sys.answer(w, slice, result.Answer{Question: "question-1", Choice: "keep"})
	w.until("指定を取り込んで PR になり、周が閉じる", realLimit, flowFinished(w))
	var got []domain.StepID
	slicesDone := 0
	for _, e := range w.entries() {
		switch {
		case e.Kind() != domain.RunEnded || e.Decision() != domain.GatePass:
		case e.Lane() == flowThemeLane:
			if e.Run().Step() == domain.StepImplement && slicesDone != 2 {
				t.Fatalf("スライスが %d つ済んだ所で、追加の指定の直しが入った", slicesDone)
			}
			got = append(got, e.Run().Step())
		case strings.HasPrefix(e.Lane(), flowThemeLane+"/s"):
			slicesDone++
		}
	}
	want := []domain.StepID{domain.StepDesign, domain.StepImplement, domain.StepCheck, domain.StepReview, domain.StepAccept, domain.StepPublish}
	if !slices.Equal(got, want) {
		t.Fatalf("テーマのレーンの並び %v（欲しいのは %v）\n%s", got, want, w.tail())
	}
	fixes := 0
	for _, b := range w.briefs(domain.StepImplement) {
		if strings.Contains(b, "人の追加の指定の直し。") {
			fixes++
		}
	}
	if fixes != 1 {
		t.Fatalf("追加の指定の直しを %d 回起こした（1回のはず）", fixes)
	}
	for _, id := range []domain.StepID{domain.StepReview, domain.StepAccept} {
		for _, b := range w.briefs(id) {
			if !strings.Contains(b, "steer-1: "+text) {
				t.Fatalf("%s の依頼文に指定が無い", id)
			}
		}
	}
	met := w.passed(flowThemeLane, domain.StepAccept).Accept.Criteria
	if !slices.ContainsFunc(met, func(c result.CriterionVerdict) bool { return c.ID == "steer-1" && c.Verdict == "met" }) {
		t.Fatalf("受け入れが指定を確かめていない: %+v", met)
	}
	w.onePullRequest()
	if out, err := sys.command(w, "steer", "--config", sys.config, "--lane", flowThemeLane, "--text", text).CombinedOutput(); err == nil || !strings.Contains(string(out), "closed") {
		t.Fatalf("PR が出た後の指定を断らない: %v %s", err, out)
	}
}
