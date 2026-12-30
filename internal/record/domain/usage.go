package domain

// WHY: 取れない訳が空だとトークン0の行になり、モデル名が無ければ読めない行として寄せられる
type Usage struct {
	input   int64
	output  int64
	cache   int64
	missing string
}

func NewUsage(input, output, cache int64) Usage {
	return Usage{input: input, output: output, cache: cache}
}

// WHY: この字の付いた問いは試行に数えない。変えると、記録済みの行が試行に数え直される
const NotStartedUsage = "not_started"

const EngineStepUsage = "engine_step"

func NewMissingUsage(why string) Usage {
	return Usage{missing: why}
}

func (u Usage) Input() int64    { return u.input }
func (u Usage) Output() int64   { return u.output }
func (u Usage) Cache() int64    { return u.cache }
func (u Usage) Missing() string { return u.missing }
