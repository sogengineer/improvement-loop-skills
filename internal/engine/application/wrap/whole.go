//declscope:core

// WHY: 違反を取り込んだ後で見つけると、同じスライスでは直せず、設計への戻りと同じ問いになる
package wrap

import (
	"context"
	"errors"
	"path/filepath"
	"slices"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const startSuffix = ".start.json"

// WHY: ran が偽なら回せていないので note は訳、真で passed が偽なら note は落ちた抜粋
type ruleRun struct {
	ran, passed bool
	note        string
}

func (w *work) rulesOn() bool { return w.d.Rules != "" && w.o.Step == domain.StepImplement }

func (w *work) prepareAgent(ctx context.Context) (formalTurn, string, error) {
	before, err := w.startRules(ctx)
	if err != nil {
		return formalTurn{}, "", err
	}
	formal := w.openFormal(ctx)
	w.room = w.measureRoom(ctx)
	brief, err := w.d.RenderBrief(w.o.Step, BriefInputs{Order: w.o, Entries: w.entries, Conflicts: w.conflicts, Refused: w.refused(), FormalDir: formal.run.Dir, RulesBefore: before, Room: w.room})
	if err != nil {
		return formal, "", message.Errorf("依頼文を組めない: %w", "Cannot build the prompt: %w", err)
	}
	return formal, brief, nil
}

// WHY: エージェントを起こす前の結果を残さないと、次の試行が自分の違反を始まる前からの物と数える
func (w *work) startRules(ctx context.Context) (string, error) {
	if !w.rulesOn() {
		return "", nil
	}
	path := filepath.Join(filepath.Dir(w.o.ResultPath), startName(w.entries, w.o.Lane)+startSuffix)
	began, _, err := w.d.ReadOutcome(path)
	if err != nil {
		run, tree, err := w.runRules(ctx)
		if err != nil {
			return "", err
		}
		began = shape.Outcome{Lane: w.o.Lane, Token: w.o.Token, Step: w.o.Step}
		if run.ran {
			began.Checks = []shape.CheckResult{{Check: w.d.Rules, Tree: tree, Passed: run.passed}}
		}
		if !run.passed {
			began.Refusal = []string{run.note}
		}
		if err := w.d.Outcomes.Write(path, began); err != nil {
			return "", message.Errorf("始まりの確かめの控えを書けない: %w", "Cannot write the record of the starting check: %w", err)
		}
	}
	w.began = began
	if len(began.Checks) > 0 && !began.Checks[0].Passed && len(began.Refusal) > 0 {
		return began.Refusal[0], nil
	}
	return "", nil
}

// WHY: 落ちた理由が自分の物と言えるのは、始まりが通っていたときだけ
func (w *work) endRules(ctx context.Context, res *result.Step, declared bool) error {
	impl := res.Implement
	switch {
	case !w.rulesOn():
		return nil
	case len(w.began.Checks) == 0:
		if len(w.began.Refusal) > 0 {
			impl.Rules = &result.Rules{Skipped: w.began.Refusal[0]}
		}
		return nil
	case len(impl.Commits) == 0 || len(impl.Conflicts) > 0 || declared && !w.declares(impl.Files):
		return nil
	}
	run, _, err := w.runRules(ctx)
	switch {
	case err != nil:
		return err
	case !run.ran:
		impl.Rules = &result.Rules{Skipped: run.note}
	case !run.passed && w.began.Checks[0].Passed:
		impl.Rules = &result.Rules{Violation: run.note}
		// WHY: 受け付ける申告は設計へ戻すので、作った分を残すために今までどおり取り込む
		if impl.Defect == "" || len(res.Questions) > 0 || !step.AcceptsDefect(w.d.Defects(w.entries, w.o.Round, w.o.Theme)) {
			impl.Merged = false
		}
	}
	return nil
}

func (w *work) declares(files []string) bool {
	declared := w.d.Declared(w.entries, w.o.Round, w.o.Theme, w.o.Slice)
	return !slices.ContainsFunc(files, func(f string) bool { return !step.Covers(declared, f) })
}

// WHY: 回せなかった分は check_ran に残さない。残すと落ちたと読まれる
func (w *work) runRules(ctx context.Context) (ruleRun, string, error) {
	tree, err := w.d.Worktree.Tree(w.o.Cwd)
	if err != nil {
		return ruleRun{}, "", message.Errorf("木のハッシュを読めない: %w", "Cannot read the tree hash: %w", err)
	}
	cr := shape.CheckResult{Check: w.d.Rules, Tree: tree}
	passedHere := slices.ContainsFunc(w.out.Checks, func(c shape.CheckResult) bool { return c.Passed && c.Check == cr.Check && c.Tree == tree })
	if passedHere || passedChecks(w.entries, tree)[cr.Check] {
		cr.Passed, cr.Reused = true, true
		w.out.Checks = append(w.out.Checks, cr)
		return ruleRun{ran: true, passed: true}, tree, nil
	}
	passed, took, failure := w.d.Checks.Run(ctx, w.o.Cwd, w.d.Rules)
	var exit CheckExitError
	if failure != nil && !errors.As(failure, &exit) {
		return ruleRun{note: message.FromError(failure).In(w.d.Language)}, tree, nil
	}
	cr.Passed, cr.Took = passed && failure == nil, took
	w.out.Checks = append(w.out.Checks, cr)
	run := ruleRun{ran: true, passed: cr.Passed}
	if !cr.Passed {
		run.note = failureLine(w.d.Language, w.d.Rules, nil)
		if failure != nil {
			run.note = message.FromError(failure).In(w.d.Language)
		}
	}
	return run, tree, nil
}
