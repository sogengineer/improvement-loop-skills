package templates

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/brief"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/reply"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const templateLimit = 8

func TestTemplatesAreAtMostEightAndMatchTheStepTable(t *testing.T) {
	entries, err := fs.ReadDir(files, "text")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) > templateLimit {
		t.Errorf("雛形が %d 個ある（上限 %d）", len(entries), templateLimit)
	}
	have := map[string]bool{}
	for _, e := range entries {
		have[strings.TrimSuffix(e.Name(), ".md")] = true
	}
	for _, name := range []string{"common", "pull_body"} {
		if !have[name] {
			t.Errorf("雛形 %s が無い", name)
		}
	}
	for _, row := range step.Table() {
		if row.Template() != "" && !have[row.Template()] {
			t.Errorf("ステップ %s の雛形 %s が無い", row.ID(), row.Template())
		}
	}
	if _, err := New().Text("nothing"); err == nil {
		t.Error("無い雛形を読めた")
	}
}

func agentInputs(id domain.StepID) brief.Inputs {
	in := brief.Inputs{Templates: New(), Round: 2, Theme: "theme-a", Slice: "slice-1", Attempt: 1,
		Documents: "設計書の該当の節", ReplyPath: "reply.md"}
	if id == domain.StepImplement {
		in.Task = "スライスを実装する"
	}
	return in
}

func TestEveryAgentStepRendersWithoutLeftoverSlots(t *testing.T) {
	for _, row := range step.Table() {
		if row.Template() == "" {
			continue
		}
		text, err := brief.Render(row.ID(), agentInputs(row.ID()))
		if err != nil {
			t.Fatalf("%s: %v", row.ID(), err)
		}
		for _, want := range []string{"設計書の該当の節", "reply.md", `"` + string(row.ID()) + `"`, "theme-a"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s の依頼文に %q が無い", row.ID(), want)
			}
		}
		if strings.Contains(text, "{{") || strings.Contains(text, "}}") {
			t.Errorf("%s の依頼文に差し込み口が残った", row.ID())
		}
		for _, header := range []string{"## 人の答え", "## 前の試行からの受け渡し", "## やり直しの理由", "## このテーマで決まったこと"} {
			if strings.Contains(text, header) {
				t.Errorf("%s: 入力が無いのに %q の節がある", row.ID(), header)
			}
		}
	}
}

func TestRealTemplatesCarryAnswersHandoffAndDecisionsWhenGiven(t *testing.T) {
	in := agentInputs(domain.StepReview)
	in.Answers = []result.Answer{{Question: "q1", Choice: "keep"}}
	in.Handoff = "前の試行の要約"
	in.Decisions = "決定の抜き出し"
	in.Redo = []string{"指摘の証拠が無い"}
	text, err := brief.Render(domain.StepReview, in)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"## 人の答え", "- q1: keep", "前の試行の要約", "決定の抜き出し", "- 指摘の証拠が無い"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q が無い", want)
		}
	}
}

func TestBriefsTellHowToWritePlaces(t *testing.T) {
	for id, wants := range map[domain.StepID][]string{
		domain.StepAccept:    {"証拠のファイル1つの場所だけ", "作業の場所の根からの相対", "1つのファイルにまとめる"},
		domain.StepDesign:    {"リポジトリの根からの相対", "末尾に `/` を付けてその下の全部を宣言する"},
		domain.StepImplement: {"末尾が `/` の物は、そのフォルダの下の全部", "実時間で待つテストを書かない", "要件の置き場"},
	} {
		text, err := brief.Render(id, agentInputs(id))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !strings.Contains(text, want) {
				t.Errorf("%s の依頼文に %q が無い", id, want)
			}
		}
	}
}

func TestEveryBriefShowsTheReplyShapeInsideTheRealFence(t *testing.T) {
	for _, row := range step.Table() {
		if row.Template() == "" {
			continue
		}
		text, err := brief.Render(row.ID(), agentInputs(row.ID()))
		if err != nil {
			t.Fatal(err)
		}
		sketch, _ := reply.Sketch(row.ID())
		if !strings.Contains(text, "```loop-result\n"+sketch+"\n```\n") {
			t.Errorf("%s の返答の見本が loop-result の囲みに入っていない:\n%s", row.ID(), text)
		}
		if _, problems := reply.Check(row.ID(), text); len(problems) != 1 || !strings.Contains(problems[0], "JSON として読めない") {
			t.Errorf("%s の依頼文から見本を囲みとして取り出せない: %q", row.ID(), problems)
		}
	}
}

func TestTemplatesUseNoRetiredWords(t *testing.T) {
	retired := []string{"核", "段", "担当", "札", "関門", "第二意見", "区切り", "模型"}
	entries, err := fs.ReadDir(files, "text")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		raw, err := fs.ReadFile(files, "text/"+e.Name())
		if err != nil {
			t.Fatal(err)
		}
		for _, word := range retired {
			if strings.Contains(string(raw), word) {
				t.Errorf("%s に使わない語 %q がある", e.Name(), word)
			}
		}
	}
}

func TestAcceptBriefShowsAPullBodySampleThatPassesTheBodyCheck(t *testing.T) {
	text, err := brief.Render(domain.StepAccept, agentInputs(domain.StepAccept))
	if err != nil {
		t.Fatal(err)
	}
	sample, err := New().Text("pull_body")
	if err != nil || !strings.Contains(text, strings.TrimRight(sample, "\n")) {
		t.Fatalf("受け入れの依頼文に見本が無い: %v\n%s", err, text)
	}
	if problems := wrap.PullBodyProblems(sample, 1, nil, func(string) bool { return true }); len(problems) != 0 {
		t.Errorf("見本の形が本文の検査に通らない: %q", problems)
	}
}

// WHY: 依頼文に採用枠の数と数え方が無いと、要求の数で数えて枠を超え、差し戻される
func TestIntakeBriefNamesTheQuotaAndCountsThemes(t *testing.T) {
	in := agentInputs(domain.StepIntake)
	in.Quota = 8
	text, err := brief.Render(domain.StepIntake, in)
	if err != nil || !strings.Contains(text, "採るテーマは 8 個まで") || !strings.Contains(text, "テーマの数で数える") {
		t.Fatalf("採用枠の数と数え方が無い: %v\n%s", err, text)
	}
	in.Quota = 0
	if text, err = brief.Render(domain.StepIntake, in); err != nil || strings.Contains(text, "採用枠") {
		t.Fatalf("採用枠なしなのに採用枠の節がある: %v", err)
	}
}
