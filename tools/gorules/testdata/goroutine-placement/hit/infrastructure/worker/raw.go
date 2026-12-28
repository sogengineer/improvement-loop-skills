package worker

func Start(f func()) { go f() }
