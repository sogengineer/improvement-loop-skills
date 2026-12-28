package application

type fakeReader struct{}

func (fakeReader) Load(name string) (string, error) { return "", nil }
