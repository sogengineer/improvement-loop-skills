package sample

func SwitchCase() bool {
	switch load() {
	case ErrGone:
		return true
	}
	return false
}
