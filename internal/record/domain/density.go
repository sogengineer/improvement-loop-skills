package domain

const (
	densityWindow = Hour
	densityCount  = 3
)

type Density struct {
	window Span
	limit  int
}

func NewDensity(window Span, limit int) Density {
	return Density{window: window, limit: limit}
}

func DefaultDensity() Density {
	return NewDensity(densityWindow, densityCount)
}

func (d Density) Window() Span { return d.window }
func (d Density) Limit() int   { return d.limit }

func (d Density) On() bool {
	return d.limit > 0 && d.window > 0
}

func (d Density) Exceeded(now Instant, at []Instant) bool {
	return d.On() && d.Count(now, at) > d.limit
}

func (d Density) Count(now Instant, at []Instant) int {
	n := 0
	for _, a := range at {
		if !now.Before(a) && now.Since(a) <= d.window {
			n++
		}
	}
	return n
}
