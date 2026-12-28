//declscope:core

package userstate

import (
	"path/filepath"

	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/userdir"
)

// WHY: 書く側と読む側が別々に場所を決めると、XDG_STATE_HOME のある機械で記録が見つからない
func Dir() (string, error) {
	base, err := userdir.Base("XDG_STATE_HOME", ".local/state")
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "improvement-loop"), nil
}
