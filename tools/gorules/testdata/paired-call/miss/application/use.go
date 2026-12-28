package application

type Door struct{}

func (Door) Acquire() error { return nil }

func Use(l Lock) error {
	if err := l.Acquire(); err != nil {
		return err
	}
	defer l.Release()
	return nil
}

func Wrapped(l Lock) error {
	err := l.Acquire()
	defer func() { l.Release() }()
	return err
}

func Unrelated(d Door) error { return d.Acquire() }
