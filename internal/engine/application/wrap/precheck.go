//declscope:core

package wrap

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: この文の頭で記録の行を読み分ける。変えると、記録済みの行が出し口の断りに読まれる
const PrePublishRefusal = "PR の前の検査が落ちた: "

const (
	BaselineQuestion = "baseline"
	baselineSkip     = "skip"
	baselineRetry    = "retry"
)

func (w *work) prePublish(ctx context.Context, pub *result.Publish) (bool, error) {
	if w.d.PrePublish == "" {
		return true, nil
	}
	tree, err := w.d.Worktree.Tree(w.o.Cwd)
	if err != nil {
		return false, fmt.Errorf("木のハッシュを読めない: %w", err)
	}
	passed, failure := w.runNamed(ctx, w.o.Cwd, shape.CheckResult{Check: w.d.PrePublish, Tree: tree})
	if !passed {
		pub.Refused = PrePublishRefusal + failure
	}
	return passed, nil
}

func (w *work) runNamed(ctx context.Context, cwd string, cr shape.CheckResult) (bool, string) {
	if passedChecks(w.entries, cr.Tree)[cr.Check] {
		cr.Passed, cr.Reused = true, true
		w.out.Checks = append(w.out.Checks, cr)
		return true, ""
	}
	passed, took, err := w.d.Checks.Run(ctx, cwd, cr.Check)
	cr.Passed, cr.Took = passed && err == nil, took
	w.out.Checks = append(w.out.Checks, cr)
	if cr.Passed {
		return true, ""
	}
	return false, failureLine(cr.Check, err)
}

// WHY: 壊れた main の上に積まないよう、エージェントを起こす前に main の中身で検査する
func (w *work) baseline(ctx context.Context) (bool, error) {
	if w.d.Baseline == "" || !step.ChecksMain(w.o.Step, w.o.Slice) || w.skipped() {
		return true, nil
	}
	tree, err := w.d.Worktree.Rev(w.o.Project, w.d.MainRef+"^{tree}")
	if err != nil {
		return false, fmt.Errorf("main の木を読めない: %w", err)
	}
	passed, failure := w.runNamed(ctx, w.o.Project, shape.CheckResult{Check: w.d.Baseline, Tree: tree})
	if !passed {
		w.out.Result = &result.Step{Questions: []result.Question{baselineQuestion(failure)}}
		w.out.Usage = domain.NewMissingUsage(engineStepUsage)
	}
	return passed, nil
}

func (w *work) skipped() bool {
	skip := false
	for _, e := range w.entries {
		if e.Lane() != w.o.Lane {
			continue
		}
		switch {
		case e.Kind() == domain.Answered:
			var a result.Answer
			skip = skip || json.Unmarshal([]byte(e.Answer()), &a) == nil && a.Question == BaselineQuestion && a.Choice == baselineSkip
		case e.Kind() == domain.RunEnded && e.Run().Step() == w.o.Step && e.Decision() == domain.GatePass:
			skip = false
		}
	}
	return skip
}

func baselineQuestion(failure string) result.Question {
	return result.Question{
		ID: BaselineQuestion, Kind: "decision", Title: "main の検査が落ちている（基本の検証）",
		Premise: "壊れた main の上に積まないよう、main の中身で検査を回したら落ちた。" + failure,
		Choices: []result.Choice{
			{ID: baselineRetry, Label: "main を直したので、もう一度回す", Effect: "同じステップで基本の検証から回し直す"},
			{ID: baselineSkip, Label: "検査を飛ばして進める", Effect: "このレーンでは、このステップが通るまで基本の検証を回さない"},
		},
		Recommended: baselineRetry, Why: "main が落ちたまま積むと、テーマの検査が main の落ちで止まる",
	}
}
