//declscope:core

package hookio

import (
	"errors"
	"os"
	"strings"
	"unicode/utf8"
)

func Exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func IsDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

func IsFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}

var ErrNotUTF8 = errors.New("UTF-8 として読めない")

// WHY: 改行を \n にそろえないと、CRLF のファイルで編集の old_string が一致せず、編集後の中身を判定できない
func ReadText(p string) (string, error) {
	data, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(data) {
		return "", ErrNotUTF8
	}
	return Universal(string(data)), nil
}

func Universal(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}
