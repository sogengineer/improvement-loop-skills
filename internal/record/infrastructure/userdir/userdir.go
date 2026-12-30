//declscope:core

package userdir

import (
	"os"
	"path/filepath"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

// WHY: XDG の決まりは絶対パスでない値を無い物と扱う。使うと、起こした場所ごとに別のフォルダになる
func Base(variable, underHome string) (string, error) {
	if base := os.Getenv(variable); filepath.IsAbs(base) {
		return base, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", message.Errorf("ホームの場所を引けない: %w", "Cannot resolve the home folder: %w", err)
	}
	return filepath.Join(home, filepath.FromSlash(underHome)), nil
}
