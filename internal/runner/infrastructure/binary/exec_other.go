//go:build !unix

//declscope:namespace exec

package binary

import "errors"

// WHY: 配る実行ファイルは darwin と linux だけ（internal/platform）。ほかの OS でも lint で組み立てられるよう、入れ替われないと返す
func Exec(string, []string, []string) error {
	return errors.New("この OS では版の実行ファイルに入れ替われない")
}
