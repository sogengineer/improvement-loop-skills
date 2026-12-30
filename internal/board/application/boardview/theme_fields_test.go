//declscope:core

package boardview_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func adopt(theme, source, why string) result.Request {
	return result.Request{ID: theme + source + why, Title: theme, Source: source, Verdict: "adopt", Theme: theme, Why: why}
}

func TestSummaryIsTheWhyOfTheFirstAdoptedRequest(t *testing.T) {
	exact, long := strings.Repeat("字", 120), strings.Repeat("字", 121)
	r := newRecord(t, 1)
	r.run("r1", domain.StepIntake, 1, domain.GatePass, result.Step{Intake: &result.Intake{Requests: []result.Request{
		{ID: "d", Theme: "甲", Verdict: "defer", Why: "見送りの訳"},
		adopt("甲", "human", "字を読めないから"), adopt("甲", "human", "2つ目"),
		adopt("乙", "ai", ""), adopt("乙", "ai", "2つ目は読まない"),
		adopt("丙", "ai", exact), adopt("丁", "ai", long), adopt("戊", "ai", "src/a.go を直す"), adopt("己", "ai", "（src/a.go）"),
	}}})
	v := r.view(boardview.Snapshot{Held: true})
	for name, want := range map[string]string{"甲": "字を読めないから", "丙": exact, "丁": strings.Repeat("字", 119) + "…", "戊": "… を直す"} {
		if got := themeOf(t, v, name).Summary; got == nil || *got != want {
			t.Errorf("%s の概要 %v（%q のはず）", name, got, want)
		}
	}
	for _, name := range []string{"乙", "己"} {
		if got := themeOf(t, v, name).Summary; got != nil {
			t.Errorf("%s の概要は空のはず: %q", name, *got)
		}
	}
	if !themeOf(t, v, "甲").Human || themeOf(t, v, "乙").Human {
		t.Error("人の要求のテーマの区別が違う")
	}
}

func TestSummaryDoesNotDependOnTheLanguage(t *testing.T) {
	r := newRecord(t, 1)
	r.run("r1", domain.StepIntake, 1, domain.GatePass, result.Step{Intake: &result.Intake{Requests: []result.Request{
		adopt("甲", "ai", "Untitled"), adopt("乙", "ai", "題の無いもの"), adopt("丙", "ai", "（src/a.go）"),
	}}})
	for _, language := range []message.Language{message.Japanese, message.English} {
		v := r.view(boardview.Snapshot{Held: true, Language: language})
		if got := themeOf(t, v, "甲").Summary; got == nil || *got != "Untitled" {
			t.Errorf("%s 甲の概要: %v", language, got)
		}
		for _, name := range []string{"乙", "丙"} {
			if got := themeOf(t, v, name).Summary; got != nil {
				t.Errorf("%s %s の概要は空のはず: %q", language, name, *got)
			}
		}
	}
}

func TestStartedAndSlicesFollowTheRuns(t *testing.T) {
	r := newRecord(t, 1)
	r.intake("r1", "甲")
	at := func() boardview.Theme { return themeOf(t, r.view(boardview.Snapshot{Held: true}), "甲") }
	if th := at(); th.Started || th.Slices != nil {
		t.Fatalf("始めていないテーマ: %v %+v", th.Started, th.Slices)
	}
	r.run("r1/甲", domain.StepDesign, 1, domain.GatePass, designResult(one, result.SlicePlan{ID: "s2", Files: []string{"b"}}))
	for i, id := range []string{"", "s1", "s2"} {
		if id != "" {
			r.run("r1/甲/"+id, domain.StepImplement, 1, domain.GatePass, result.Step{Implement: &result.Implement{}})
		}
		if th := at(); !th.Started || th.Slices == nil || *th.Slices != (boardview.Slices{Done: i, Total: 2}) {
			t.Fatalf("スライス %d 本済み: %+v", i, th.Slices)
		}
	}
}

func TestAfterListsThePullNumbersAndSkipsAPullWithoutOne(t *testing.T) {
	r := measured(t)
	for i, name := range []string{"甲", "乙", "丙"} {
		number := []int{0, 31, 45}[i]
		r.run("r1/"+name, domain.StepPublish, 8, domain.GatePass, result.Step{Publish: &result.Publish{Number: number, State: "draft"}})
	}
	v := r.view(boardview.Snapshot{Held: true})
	for name, want := range map[string][]int{"甲": {}, "乙": {}, "丙": {31}} {
		if got := themeOf(t, v, name).PRs[0].After; !reflect.DeepEqual(got, want) {
			t.Errorf("%s が待つ PR %v（%v のはず）", name, got, want)
		}
	}
}

func TestStartedAtIsTheFirstLineOfTheRecord(t *testing.T) {
	r := newRecord(t, 1)
	if v := r.view(boardview.Snapshot{}); v.StartedAt == nil || *v.StartedAt != int64(minute) {
		t.Fatalf("始まりの時刻: %v", v.StartedAt)
	}
	if v := boardview.Build(boardview.Snapshot{}, minute); v.StartedAt != nil {
		t.Fatalf("空の記録の始まり: %v", *v.StartedAt)
	}
}
