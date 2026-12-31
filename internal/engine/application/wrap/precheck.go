//declscope:core

package wrap

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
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
		return false, message.Errorf("木のハッシュを読めない: %w", "Cannot read the tree hash: %w", err)
	}
	passed, failure := w.runNamed(ctx, w.o.Cwd, shape.CheckResult{Check: w.d.PrePublish, Tree: tree})
	if !passed {
		pub.Refused = PrePublishRefusal + failureLine(w.d.Language, w.d.PrePublish, failure)
	}
	return passed, nil
}

func (w *work) runNamed(ctx context.Context, cwd string, cr shape.CheckResult) (bool, error) {
	if passedChecks(w.entries, cr.Tree)[cr.Check] {
		cr.Passed, cr.Reused = true, true
		w.out.Checks = append(w.out.Checks, cr)
		return true, nil
	}
	passed, took, err := w.d.Checks.Run(ctx, cwd, cr.Check)
	cr.Passed, cr.Took = passed && err == nil, took
	w.out.Checks = append(w.out.Checks, cr)
	return cr.Passed, err
}

// WHY: 壊れた main の上に積まないよう、エージェントを起こす前に main の中身で検査する
func (w *work) baseline(ctx context.Context) (bool, error) {
	if w.d.Baseline == "" || !step.ChecksMain(w.o.Step, w.o.Slice) || w.skipped() {
		return true, nil
	}
	tree, err := w.d.Worktree.Rev(w.o.Project, w.d.MainRef+"^{tree}")
	if err != nil {
		return false, message.Errorf("main の木を読めない: %w", "Cannot read the tree of main: %w", err)
	}
	passed, failure := w.runNamed(ctx, w.o.Project, shape.CheckResult{Check: w.d.Baseline, Tree: tree})
	if !passed {
		w.out.Result = &result.Step{Questions: []result.Question{baselineQuestion(w.d.Language, w.d.Baseline, failure)}}
		w.out.Usage = domain.NewMissingUsage(domain.EngineStepUsage)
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

// WHY: errors.Join で足すと組の誤りが外れ、英語のループでも日本語の字になる
func notZeroExit(err error) error {
	if err == nil {
		return message.Errorf("終了コードが0でない", "the exit code is not 0")
	}
	return message.Errorf("%w\n終了コードが0でない", "%w\nthe exit code is not 0", err)
}

func shortFailure(name string, err error) string {
	var exit CheckExitError
	switch {
	case errors.As(err, &exit):
		return fmt.Sprintf("%s failed with exit code %d.", name, exit)
	case err != nil:
		return name + " could not be run."
	}
	return name + " failed."
}

func baselineQuestion(l message.Language, name string, err error) result.Question {
	say := func(t message.Text) string { return t.In(l) }
	q := result.Question{
		ID: BaselineQuestion, Kind: "decision",
		Title: say(message.New("main の検査が落ちている（基本の検証）", "The checks of main are failing (baseline check)")),
		// WHY: 検査の出力はパスやハッシュを含むので、英語の問いには載せない
		Premise: say(message.New("壊れた main の上に積まないよう、main の中身で検査を回したら落ちた。%s",
			"To avoid building on a broken main, the checks ran on the contents of main and failed. %s",
			message.Rendered(failureLine(message.Japanese, name, err), shortFailure(name, err)+" Run the checks on main to see the output."))),
		Choices: []result.Choice{
			{ID: baselineRetry, Label: say(message.New("main を直したので、もう一度回す", "main is fixed, run again")),
				Effect: say(message.New("同じステップで基本の検証から回し直す", "Runs the same step again from the baseline check"))},
			{ID: baselineSkip, Label: say(message.New("検査を飛ばして進める", "Skip the check and go on")),
				Effect: say(message.New("このレーンでは、このステップが通るまで基本の検証を回さない", "This lane runs no baseline check until this step passes"))},
		},
		Recommended: baselineRetry,
		Why:         say(message.New("main が落ちたまま積むと、テーマの検査が main の落ちで止まる", "Building on a failing main stops the theme checks on the failures of main")),
	}
	var exit CheckExitError
	// WHY: 起こせなかっただけで落ちたと言うと、壊れていない main を直しに行かせる
	if l == message.English && err != nil && !errors.As(err, &exit) {
		q.Title = "The checks of main could not be run (baseline check)"
		q.Premise = "The checks run on the contents of main first, to avoid building on a broken main. " + shortFailure(name, err) +
			" It is not known whether main passes. Fix what keeps the checks from running, then run again."
		q.Choices[0].Label = "The checks can run now, run again"
		q.Why = "Going on without this check means a failure of main, if there is one, stops the theme checks later"
	}
	return q
}
