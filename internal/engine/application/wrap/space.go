//declscope:core

package wrap

import (
	"context"
	"fmt"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	spaceQuestion = "free-space"
	spaceRetry    = "retry"
	spaceGB       = 1e9
	spaceTenth    = 100_000_000
)

// WHY: 今ある作業の場所でも測ると、使い続けるだけのテーマまで空きの不足で止まる
func (w *work) lacksSpace(ctx context.Context, row step.Row) bool {
	if w.d.MinFree == 0 || row.Target() == step.PerRound || w.d.Worktree.Exists(w.o.Cwd, ".git") {
		return false
	}
	free, err := w.d.Worktree.FreeSpace(ctx, w.o.Cwd)
	if err == nil && free >= w.d.MinFree {
		return false
	}
	w.out.Result = &result.Step{Questions: []result.Question{askSpace(free, w.d.MinFree, err)}}
	w.out.Usage = domain.NewMissingUsage(domain.NotStartedUsage)
	return true
}

// WHY: err の字は場所のパスを含むので、画面に出る問いの文には入れない
func askSpace(free, limit int64, err error) result.Question {
	title, found := "ディスクの空きが足りず、作業の場所を作れない", fmt.Sprintf("空きは %.1fGB で、下限の %gGB を下回っている。", float64(free/spaceTenth*spaceTenth)/spaceGB, float64(limit)/spaceGB)
	if err != nil {
		title, found = "ディスクの空きを測れず、作業の場所を作れない", fmt.Sprintf("空きが下限の %gGB 以上あるかを確かめられなかった。", float64(limit)/spaceGB)
	}
	return result.Question{
		ID: spaceQuestion, Kind: "decision", Title: title,
		Premise:     found + "このテーマの作業だけを止めていて、何も消していない。",
		Choices:     []result.Choice{{ID: spaceRetry, Label: "もう一度", Effect: "空きを測り直す。足りていれば進み、足りなければまたここで待つ"}},
		Recommended: spaceRetry, Why: "ディスクを空けてから選ぶと、このテーマの続きから進む",
	}
}
