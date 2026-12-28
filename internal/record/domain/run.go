package domain

type Run struct {
	step    StepID
	target  Target
	attempt int
}

func NewRun(step StepID, target Target, attempt int) Run {
	return Run{step: step, target: target, attempt: attempt}
}

func (r Run) Step() StepID   { return r.step }
func (r Run) Target() Target { return r.target }
func (r Run) Attempt() int   { return r.attempt }
