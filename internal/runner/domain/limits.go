package domain

import (
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	record "github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TableLimits() record.Limits {
	limits := record.DefaultLimits()
	for _, row := range step.Table() {
		limits = limits.WithStep(row.ID(), row.Tries(), record.Span(row.LeaseMinutes())*record.Minute)
	}
	return limits
}

// WHY: 重い検査を回すステップをここで落とすと、同時実行数の上限を超えて回る
func LimitsHeavy(run record.Run, baseline bool) bool {
	id := run.Step()
	return id == record.StepCheck || id == record.StepPublish || (baseline && step.ChecksMain(id, run.Target().Slice()))
}
