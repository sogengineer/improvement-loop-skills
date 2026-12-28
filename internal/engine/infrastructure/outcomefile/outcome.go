//declscope:core

package outcomefile

import (
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/stepfile"
)

type writer struct{}

func NewWriter() wrap.OutcomePort {
	return writer{}
}

func (writer) Write(path string, o shape.Outcome) error {
	raw, err := stepfile.EncodeOutcome(toFile(o))
	if err != nil {
		return err
	}
	return stepfile.Replace(path, raw)
}

func toFile(o shape.Outcome) stepfile.Outcome {
	f := stepfile.Outcome{
		Lane: o.Lane, Token: o.Token, Step: string(o.Step), Reason: string(o.Reason), Model: o.Model,
		WakeAt: o.WakeAt, Refusal: o.Refusal, Reply: o.Reply, Denied: o.Denied, StepResult: o.Result,
	}
	if o.Usage.Missing() != "" {
		f.UsageMissing = o.Usage.Missing()
	} else {
		f.Usage = &stepfile.OutcomeUsage{Input: o.Usage.Input(), Output: o.Usage.Output(), Cache: o.Usage.Cache()}
	}
	for _, c := range o.Checks {
		f.Checks = append(f.Checks, stepfile.OutcomeCheck{Check: c.Check, Tree: c.Tree, Passed: c.Passed, TookMS: int64(c.Took), FullRunReason: c.FullRunReason, Reused: c.Reused})
	}
	return f
}
