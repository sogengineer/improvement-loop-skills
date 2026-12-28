package application

type fileLock struct{}

func (*fileLock) Acquire() error { return nil }

func (*fileLock) Release() {}

func Closure(l *fileLock) func() error {
	defer l.Release()
	return func() error { return l.Acquire() }
}
