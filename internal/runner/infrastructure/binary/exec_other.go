//go:build !unix

//declscope:namespace exec

package binary

import "github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"

// WHY: 配る実行ファイルは darwin と linux だけ（internal/platform）。ほかの OS でも lint で組み立てられるよう、入れ替われないと返す
func Exec(string, []string, []string) error {
	return message.Errorf("この OS では版の実行ファイルに入れ替われない", "Cannot switch to a versioned executable on this OS")
}
