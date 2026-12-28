package contractcli

import (
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/stepfile"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

//declscope:shared
const (
	sampleLane  = "r1/theme-a"
	sampleSlice = "r1/theme-a/slice-1"
	sampleTree  = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"
)

//declscope:shared
func sampleImplement() *result.Implement {
	return &result.Implement{Commits: []string{"1f0c3de"}, Files: []string{"src/a.go"}, Merged: true,
		Handoff: result.Handoff{Files: []string{"src/a.go"}, CriteriaMet: []string{"c1"}, Notes: "c2 は次のスライス"},
		Replies: []result.FindingReply{{Finding: "f1", Action: "fixed", Evidence: "src/a.go:12",
			Guard: &result.Guard{File: "src/a_test.go", Name: "TestSavingReadsBackFirst"}}}}
}

func sampleOutcome(lane string, id domain.StepID, model string, usage *stepfile.OutcomeUsage, missing string, r result.Step) stepfile.Outcome {
	return stepfile.Outcome{Lane: lane, Token: 1, Step: string(id), Reason: string(domain.ReplyRecorded), Model: model, Usage: usage,
		UsageMissing: missing, StepResult: &r}
}

//declscope:shared
func sampleOutcomes() []stepfile.Outcome {
	const engineStep = "エージェントを起こしていない"
	usage := &stepfile.OutcomeUsage{Input: 1200, Output: 340, Cache: 56000}
	check := sampleOutcome(sampleLane, domain.StepCheck, "", nil, engineStep,
		result.Step{Check: &result.Check{Tree: sampleTree, Passed: false, Failures: "TestA が落ちた", Quarantined: []string{"TestFlaky"}}})
	check.Checks = []stepfile.OutcomeCheck{{Check: "G1", Tree: sampleTree, Passed: false, TookMS: 61000, FullRunReason: "検査の表を変えた"}}
	refused := stepfile.Outcome{Lane: sampleLane, Token: 2, Step: string(domain.StepReview), Reason: string(domain.ReplyRefused), Model: "codex",
		Usage: usage, Refusal: []string{"findings[0].severity が high・medium・low のどれでもない"}, Denied: []string{"git push"}}
	limited := stepfile.Outcome{Lane: sampleLane, Token: 3, Step: string(domain.StepReview), Reason: string(domain.UsageLimit),
		UsageMissing: "使用量の上限で出力が無い", WakeAt: "2027-01-04T01:12:00Z"}
	return []stepfile.Outcome{
		sampleOutcome("r1", domain.StepIntake, "opus", usage, "", result.Step{Intake: &result.Intake{Requests: []result.Request{
			{ID: "req-1", Title: "検索を速くする", Source: "human", Score: 8, Verdict: "adopt", Theme: "theme-a", Branch: "speed-up-search", Why: "利用者が検索の結果を待たされる（src/a.go:12）"},
			{ID: "req-2", Title: "色を足す", Source: "ai", Score: 2, Verdict: "defer", ReconsiderWhen: "画面の作り直しの後"},
			{ID: "req-3", Title: "検索の結果が空になる", Source: "human", Score: 7, Verdict: "adopt", Theme: "theme-b", Branch: "fix-empty-search", Why: "利用者が検索しても何も出ない（src/a.go:30）", Remediates: 9}}}}),
		sampleOutcome(sampleLane, domain.StepDesign, "opus", usage, "", result.Step{
			Design: &result.Design{Document: "themes/theme-a/design.md",
				Premises: []result.Premise{{Claim: "検索は全件を読んでいる"}, {Claim: "索引は無い", Miss: "citation"}},
				Criteria: []result.Criterion{{ID: "c1", Text: "1万件で1秒以内", Verify: "計測のテスト"}},
				Slices:   []result.SlicePlan{{ID: "slice-1", Title: "索引を足す", Files: []string{"src/a.go"}, Criteria: []string{"c1"}}}},
			Questions: []result.Question{{ID: "q1", Kind: "decision", Title: "古い検索を残すか", Premise: "2つの画面が古い検索を使っている",
				Choices:     []result.Choice{{ID: "keep", Label: "残す", Effect: "画面は変わらない"}, {ID: "drop", Label: "消す", Effect: "2つの画面を直す"}},
				Recommended: "keep", Why: "直す範囲が小さい"}}}),
		sampleOutcome(sampleSlice, domain.StepImplement, "sonnet", usage, "", result.Step{Implement: sampleImplement()}),
		check,
		sampleOutcome(sampleLane, domain.StepReview, "codex", usage, "", result.Step{Review: &result.Review{Findings: []result.Finding{
			{ID: "f1", Severity: "medium", Location: "src/a.go:12", Evidence: "空の入力で落ちる", Text: "空の入力を確かめていない"}}}}),
		sampleOutcome(sampleLane, domain.StepAccept, "sonnet", usage, "", result.Step{Accept: &result.Accept{
			Criteria: []result.CriterionVerdict{{ID: "c1", Verdict: "met", Evidence: "evidence/c1.txt"}},
			PullBody: "/loops/loop-1/r1-theme-a-pull-body.md", PullBodyText: "## そもそもこの PR は何か"}}),
		sampleOutcome(sampleLane, domain.StepPublish, "", nil, engineStep, result.Step{Publish: &result.Publish{
			Number: 12, State: "draft", Head: "1f0c3de", MainHead: "9a8b7c6", Tree: sampleTree}}),
		sampleOutcome("r1", domain.StepRetro, "opus", usage, "", result.Step{Retro: &result.Retro{Metrics: "rounds/1/metrics.json",
			Review: "rounds/1/retro.md", Requests: []result.RetroRequest{{Title: "検査を速くする", Text: "同じ検査が2回落ちた"}}}}),
		refused, limited,
	}
}
