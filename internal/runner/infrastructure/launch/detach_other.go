//go:build !unix

//declscope:core

package launch

import "github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"

// WHY: 配る実行ファイルは darwin と linux だけ。ほかの OS でも lint で組み立てられるよう、断るだけにする
func Detach(string, []string, string) error {
	return message.Errorf("この OS ではランナーを切り離して起こせない", "The runner cannot be started detached on this OS")
}
