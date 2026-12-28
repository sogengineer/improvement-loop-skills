//declscope:core

package usercache

import (
	"path/filepath"

	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/userdir"
)

// WHY: 書く側と読む側が別々に場所を決めると、XDG_CACHE_HOME のある機械で控えが見つからない
func Dir(name string) (string, error) {
	base, err := userdir.Base("XDG_CACHE_HOME", ".cache")
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "improvement-loop", name), nil
}
