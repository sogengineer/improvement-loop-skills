//go:build !unix

//declscope:core

package makework

import (
	"os"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

// WHY: 配る実行ファイルは darwin と linux だけ。ほかの OS でも lint で組み立てられるよう、断るだけにする
func detach(string, []string, string, string, *os.File) error {
	return message.Errorf("この OS では動画を作れない", "videos cannot be made on this OS")
}

func inheritedLock(string) *os.File { return nil }
