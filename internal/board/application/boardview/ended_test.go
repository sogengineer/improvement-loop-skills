//declscope:core

package boardview_test

import (
	"reflect"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func pullOut(number int, state string) result.Step {
	return result.Step{Publish: &result.Publish{Number: number, State: state}}
}

func TestEndedAtIsTheTimeOfTheLineThatEndedTheTheme(t *testing.T) {
	r := newRecord(t, 1)
	r.intake("r1", "済んだ", "閉じた", "やめた", "外れた", "ほか", "待つ")
	at := map[string]domain.Instant{}
	missed := designResult(one)
	missed.Design.Premises[0].Miss = "purpose"

	r.run("r1/済んだ", domain.StepPublish, 1, domain.GatePass, pullOut(1, "draft"))
	r.run("r1/済んだ/main-1", domain.StepPublish, 1, domain.GatePass, pullOut(1, "merged"))
	at["済んだ"] = r.at
	r.run("r1/済んだ/main-2", domain.StepPublish, 1, domain.GatePass, pullOut(1, "merged"))
	r.run("r1/閉じた", domain.StepPublish, 1, domain.GatePass, pullOut(2, "closed"))
	at["閉じた"] = r.at
	r.run("r1/閉じた/main-1", domain.StepPublish, 1, domain.GatePass, pullOut(2, "closed"))
	r.run("r1/やめた", domain.StepDesign, 1, domain.GateAsk, result.Step{})
	r.at += minute
	r.add(domain.NewInstructionEntry(r.stamp("r1/やめた", 0), domain.Abandon))
	at["やめた"] = r.at
	r.run("r1/外れた", domain.StepDesign, 1, domain.GateAbandon, missed)
	at["外れた"] = r.at
	r.run("r1/ほか", domain.StepDesign, 1, domain.GateAbandon, result.Step{})
	at["ほか"] = r.at
	r.run("r1/待つ", domain.StepPublish, 1, domain.GatePass, pullOut(3, "open"))

	v := r.view(boardview.Snapshot{Held: true})
	for name, want := range at {
		th := themeOf(t, v, name)
		if th.EndedAt == nil || *th.EndedAt != int64(want) {
			t.Errorf("%s（%s）の終わった時刻 %v（%d のはず）", name, th.State, th.EndedAt, want)
		}
	}
	if th := themeOf(t, v, "待つ"); th.State != "awaiting_merge" || th.EndedAt != nil {
		t.Errorf("終わっていないテーマ: %s %v", th.State, th.EndedAt)
	}
}

func TestPastHoldsOnlyTheEndedThemesOfEarlierRounds(t *testing.T) {
	r := newRecord(t, 2)
	r.intake("r1", "開いた", "済んだ", "閉じた", "途中")
	r.run("r1/開いた", domain.StepPublish, 1, domain.GatePass, pullOut(1, "open"))
	r.run("r1/済んだ", domain.StepPublish, 1, domain.GatePass, pullOut(2, "merged"))
	r.run("r1/閉じた", domain.StepPublish, 1, domain.GatePass, pullOut(0, "closed"))
	r.run("r1/途中", domain.StepDesign, 1, domain.GatePass, designResult(one))
	if v := r.view(boardview.Snapshot{Held: true}); v.Past == nil || len(v.Past) != 0 || len(v.Themes) != 4 {
		t.Fatalf("今の周の終わったテーマは themes: %+v %+v", v.Past, v.Themes)
	}
	r.run("r1", domain.StepRetro, 1, domain.GatePass, result.Step{})
	r.intake("r2", "次")
	v := r.view(boardview.Snapshot{Held: true})
	titles := func(list []boardview.Theme) []string {
		out := make([]string, 0, len(list))
		for _, th := range list {
			out = append(out, th.Title)
		}
		return out
	}
	if !reflect.DeepEqual(titles(v.Themes), []string{"開いた", "次"}) || !reflect.DeepEqual(titles(v.Past), []string{"済んだ", "閉じた"}) {
		t.Fatalf("themes %v・past %v", titles(v.Themes), titles(v.Past))
	}
	if len(v.Themes[1].PRs) != 0 || v.Themes[1].PRs == nil || len(v.Past[0].PRs) != 1 || *v.Past[0].PRs[0].Number != 2 {
		t.Fatalf("PR の並び: %+v %+v", v.Themes[1].PRs, v.Past[0].PRs)
	}
}
