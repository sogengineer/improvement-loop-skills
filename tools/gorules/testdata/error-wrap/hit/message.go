package sample

func Message() bool {
	err := load()
	return err != nil && err.Error() == "gone"
}
