package sample

func Handled() error {
	if err := save(); err != nil {
		return err
	}
	return nil
}
