//go:build !unix

//declscope:core

package launch

import "errors"

// WHY: 配る実行ファイルは darwin と linux だけ。ほかの OS でも lint で組み立てられるよう、断るだけにする
func Detach(string, []string, string) error {
	return errors.New("この OS ではランナーを切り離して起こせない")
}
