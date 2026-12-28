package sample

func AnyCompare() bool {
	return any(load()) == any(ErrGone)
}
