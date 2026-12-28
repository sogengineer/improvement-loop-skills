package sample

type OwnErr struct{ Err error }

func (e *OwnErr) Error() string { return "own" }

func (e *OwnErr) Unwrap() error { return e.Err }

func OwnWrap() error {
	return &OwnErr{Err: load()}
}
