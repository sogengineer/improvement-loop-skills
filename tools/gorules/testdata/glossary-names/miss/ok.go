package sample

type StepRunner struct{ ID int `json:"step_id"` }

func Discard() int { return 0 }

func scorecard() int { return 1 }

func Encore() int { return 2 }

func hardcore() int { return 3 }

func Engine() int { return 4 }

func Cardinal() int { return 5 }

func Stagecoach() int { return 6 }

func Walk(xs []int) int {
	n := 0
	for step, count := range xs {
		n += step + count
	}
loop:
	for {
		break loop
	}
	return n
}

type Tagged struct {
	A int `json:"step-id"`
	B int `yaml:"step.id"`
	C int `json:"step2"`
	D int `json:"-"`
}

func Keyed() map[string]int { return map[string]int{"stage": 1, "card": 2} }
