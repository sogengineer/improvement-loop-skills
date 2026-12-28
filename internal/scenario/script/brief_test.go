package script

import (
	"encoding/json"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/templates"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestParseHeaderReadsTheFirstLineOfEachSlot(t *testing.T) {
	brief := "step: implement\nround: 2\ntheme: quick-save\nslice: s1\nattempt: 3\nreply_path: /tmp/r.md\n\n## 人の答え\nstep: design\n"
	h := ParseHeader(brief)
	if h.Step != "implement" || h.Round != 2 || h.Attempt != 3 || h.ReplyPath != "/tmp/r.md" {
		t.Fatalf("頭の行を読めていない: %+v", h)
	}
	if got := h.Lane(); got != "r2/quick-save/s1" {
		t.Fatalf("スライスのレーンの名前が %q", got)
	}
	if got := ParseHeader("step: intake\nround: 1\n").Lane(); got != "r1" {
		t.Fatalf("周のレーンの名前が %q", got)
	}
}

func TestBehaviorMatchesStepLaneAgentAndCount(t *testing.T) {
	s := Script{Rules: []Rule{{Step: "review", Agent: "codex", Do: DoUsageLimit}, {Step: "design", Do: DoCrash, On: []int{2}}}}
	cases := []struct {
		agent, step string
		count       int
		want        string
	}{
		{"codex", "review", 1, DoUsageLimit},
		{"claude", "review", 1, DoReply},
		{"claude", "design", 1, DoReply},
		{"claude", "design", 2, DoCrash},
	}
	for _, c := range cases {
		if got := s.Behavior(c.agent, c.step, "r1/quick-save", c.count); got != c.want {
			t.Fatalf("%s の %s の %d 回目が %q（%q のはず）", c.agent, c.step, c.count, got, c.want)
		}
	}
}

func TestParseHeaderReadsTheRealBrief(t *testing.T) {
	design, err := json.Marshal(result.Step{Design: &result.Design{Document: "d", Slices: []result.SlicePlan{
		{ID: "s1", Title: "保存の口", Files: []string{"src/save.ts", "src/save_test.ts"}, Criteria: []string{"c1"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	end, err := domain.NewJudgedEntry(domain.NewStamp(1, 2, "r2/quick-save", 1), domain.NewRun(domain.StepDesign, domain.NewTarget("quick-save", ""), 1),
		domain.GatePass, false, string(design))
	if err != nil {
		t.Fatal(err)
	}
	briefs := engine.NewBriefs(templates.New(), t.TempDir())
	order := shape.Order{Round: 2, Lane: "r2/quick-save/s1", Step: domain.StepImplement, Theme: "quick-save", Slice: "s1", Attempt: 3}
	text, err := briefs.Render(domain.StepImplement, wrap.BriefInputs{Order: order, Entries: []domain.Entry{end}})
	if err != nil {
		t.Fatal(err)
	}
	h := ParseHeader(text)
	if h.Step != "implement" || h.Round != 2 || h.Theme != "quick-save" || h.Slice != "s1" || h.Attempt != 3 || h.Lane() != "r2/quick-save/s1" {
		t.Fatalf("本物の依頼文の頭を読めていない: %+v", h)
	}
	if len(h.Files) != 2 || h.Files[0] != "src/save.ts" || h.Files[1] != "src/save_test.ts" {
		t.Fatalf("触るファイルを読めていない: %v", h.Files)
	}
	order = shape.Order{Round: 1, Lane: "r1", Step: domain.StepIntake, Attempt: 1}
	text, err = briefs.Render(domain.StepIntake, wrap.BriefInputs{Order: order})
	if err != nil {
		t.Fatal(err)
	}
	if h := ParseHeader(text); h.Step != "intake" || h.Lane() != "r1" || h.Files != nil {
		t.Fatalf("周の依頼文の頭を読めていない: %+v", h)
	}
}
