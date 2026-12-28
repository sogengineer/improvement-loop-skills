package application

func Other(l Lock) {
	defer func() { _ = 1 }()
	_ = l.Acquire()
}
