package stepfile

import (
	"os"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

// WHY: 一時の名は固定なので書き手は1つに限る。増やすと一時のファイルを上書きし合う
func Replace(path string, raw []byte) error {
	tmp := path + ".tmp"
	err := os.WriteFile(tmp, raw, 0o600)
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp) // WHY: 半端な一時のファイルを残さない
		return message.Errorf("%s を書けない: %w", "Cannot write %s: %w", path, err)
	}
	return nil
}
