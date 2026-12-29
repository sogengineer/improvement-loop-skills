//declscope:core

package wrap

import (
	"context"
	"fmt"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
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
	w.out.Result = &result.Step{Questions: []result.Question{askSpace(w.d.Language, free, w.d.MinFree, err)}}
	w.out.Usage = domain.NewMissingUsage(domain.NotStartedUsage)
	return true
}

// WHY: err の字は場所のパスを含むので、画面に出る問いの文には入れない
func askSpace(l message.Language, free, limit int64, err error) result.Question {
	low := fmt.Sprintf("%g", float64(limit)/spaceGB)
	title := message.New("ディスクの空きが足りず、作業の場所を作れない", "Not enough free disk space to create the workspace")
	found := message.New("空きは %sGB で、下限の %sGB を下回っている。", "Free space is %sGB, below the minimum of %sGB.",
		fmt.Sprintf("%.1f", float64(free/spaceTenth*spaceTenth)/spaceGB), low)
	if err != nil {
		title = message.New("ディスクの空きを測れず、作業の場所を作れない", "Cannot measure the free disk space, so the workspace is not created")
		found = message.New("空きが下限の %sGB 以上あるかを確かめられなかった。", "Could not check that at least %sGB is free.", low)
	}
	premise := message.New("%sこのテーマの作業だけを止めていて、何も消していない。", "%s Only the work of this theme is stopped, and nothing has been deleted.", found)
	retry := result.Choice{ID: spaceRetry, Label: message.New("もう一度", "Try again").In(l),
		Effect: message.New("空きを測り直す。足りていれば進み、足りなければまたここで待つ", "Measures the space again, then goes on if there is enough or waits here if not").In(l)}
	why := message.New("ディスクを空けてから選ぶと、このテーマの続きから進む", "Free up disk space, then choose this to continue the theme where it stopped")
	return result.Question{ID: spaceQuestion, Kind: "decision", Title: title.In(l), Premise: premise.In(l),
		Choices: []result.Choice{retry}, Recommended: spaceRetry, Why: why.In(l)}
}
