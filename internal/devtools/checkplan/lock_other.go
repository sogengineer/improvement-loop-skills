//go:build !unix

//declscope:core

// WHY: 配る実行ファイルは darwin と linux だけ（internal/platform）。ほかの OS でも lint で組み立てられるよう、ロックを取らずに回す
package checkplan

func withLock(_ string, run func() error) error {
	return run()
}
