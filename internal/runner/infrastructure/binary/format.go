package binary

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

func FormatPath(dir string, format int) string {
	return filepath.Join(dir, fmt.Sprintf("loopctl-format-%d", format))
}

func KeepFormat(dir, self string, format int) error {
	dst := FormatPath(dir, format)
	if _, err := os.Stat(dst); err == nil {
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return message.Errorf("版の実行ファイルを確かめられない: %w", "Cannot check the versioned executable: %w", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return message.Errorf("版の実行ファイルの置き場を作れない: %w", "Cannot create the folder for versioned executables: %w", err)
	}
	src, err := os.Open(self)
	if err != nil {
		return message.Errorf("自分の実行ファイルを開けない: %w", "Cannot open this executable: %w", err)
	}
	defer func() {
		_ = src.Close() // WHY: 読むだけのファイル。閉じる誤りで失う物は無い
	}()
	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o700)
	if err != nil {
		return message.Errorf("版の実行ファイルを書けない: %w", "Cannot write the versioned executable: %w", err)
	}
	_, err = io.Copy(out, src)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return message.Errorf("版の実行ファイルを写せない: %w", "Cannot copy the versioned executable: %w", err)
	}
	if err := os.Rename(tmp, dst); err != nil {
		return message.Errorf("版の実行ファイルを置けない: %w", "Cannot put the versioned executable in place: %w", err)
	}
	return nil
}
