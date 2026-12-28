package sample

func load() error { return nil }

func Ok() bool {
	err := load()
	if err == nil {
		return true
	}
	return err != nil
}
