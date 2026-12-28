package domain

type Stamp struct {
	at    Instant
	round int
	lane  string
	token int64
}

func NewStamp(at Instant, round int, lane string, token int64) Stamp {
	return Stamp{at: at, round: round, lane: lane, token: token}
}

func (s Stamp) At() Instant  { return s.at }
func (s Stamp) Round() int   { return s.round }
func (s Stamp) Lane() string { return s.lane }
func (s Stamp) Token() int64 { return s.token }
