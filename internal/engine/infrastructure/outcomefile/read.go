//declscope:core

package outcomefile

import (
	"os"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/stepfile"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type reader struct{}

// WHY: 読めない時刻は誤りにせず 0 にする。0 ならエンジンが既定の待ちを足す
func NewReader() engine.OutcomeReader {
	return reader{}
}

func (reader) Read(path string) (shape.Outcome, domain.Instant, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return shape.Outcome{}, 0, message.Errorf("結果のファイルを読めない: %w", "Cannot read the result file: %w", err)
	}
	f, err := stepfile.DecodeOutcome(raw)
	if err != nil {
		return shape.Outcome{}, 0, err
	}
	o := shape.Outcome{Lane: f.Lane, Token: f.Token, Step: domain.StepID(f.Step), Reason: domain.Reason(f.Reason), Model: f.Model,
		WakeAt: f.WakeAt, Refusal: f.Refusal, Reply: f.Reply, Denied: f.Denied, Result: f.StepResult, Usage: domain.NewMissingUsage(f.UsageMissing)}
	if f.Usage != nil {
		o.Usage = domain.NewUsage(f.Usage.Input, f.Usage.Output, f.Usage.Cache)
	}
	for _, c := range f.Checks {
		o.Checks = append(o.Checks, shape.CheckResult{Check: c.Check, Tree: c.Tree, Passed: c.Passed, Took: domain.Span(c.TookMS),
			FullRunReason: c.FullRunReason, Reused: c.Reused})
	}
	var wake domain.Instant
	if at, err := time.Parse(time.RFC3339, f.WakeAt); err == nil {
		wake = domain.Instant(at.UnixMilli())
	}
	return o, wake, nil
}
