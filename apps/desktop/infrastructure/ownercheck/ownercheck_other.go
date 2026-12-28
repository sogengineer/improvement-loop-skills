//go:build !darwin

//declscope:core

package ownercheck

import (
	"context"
	"errors"
)

// WHY: 確かめられない OS で通すと、誰でもマージできる
func Ask(context.Context, string) error {
	return errors.New("この OS では本人確認ができない")
}
