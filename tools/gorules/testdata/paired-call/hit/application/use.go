package application

func Use(l Lock) error {
	if err := l.Acquire(); err != nil {
		return err
	}
	return nil
}
