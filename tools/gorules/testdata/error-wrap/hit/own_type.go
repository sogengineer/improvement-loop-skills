package sample

type OwnErr struct{ Msg string }

func (e *OwnErr) Error() string { return e.Msg }

func OwnType() error {
	return &OwnErr{Msg: load().Error()}
}
