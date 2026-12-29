//declscope:core

package launch

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/usercache"
)

// WHY: ループのフォルダに置くと、無人のエージェントが書き換えて、再開したランナーの上限を外せる
func keptPath(loop string) (string, error) {
	abs, err := filepath.Abs(loop)
	if err != nil {
		return "", message.Errorf("%s の場所を引けない: %w", "Cannot resolve the path of %s: %w", loop, err)
	}
	dir, err := usercache.Dir("launch")
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(abs))
	return filepath.Join(dir, hex.EncodeToString(sum[:])+".json"), nil
}

// WHY: 実行ファイルや環境まで控えると、控えを書き換えられたとき、再開で別のプログラムが動く
func Keep(loop string, limits []string) error {
	path, err := keptPath(loop)
	if err != nil {
		return err
	}
	body, err := json.Marshal(limits)
	if err == nil {
		dir := filepath.Dir(path)
		// WHY: 前からあるフォルダとファイルの許可は、作る呼び出しでは変わらない
		err = errors.Join(os.MkdirAll(dir, 0o700), os.Chmod(dir, 0o700), os.WriteFile(path, body, 0o600), os.Chmod(path, 0o600))
	}
	if err != nil {
		return message.Errorf("起動の控えを書けない: %w", "Cannot write the launch record: %w", err)
	}
	return nil
}

func Kept(loop string) []string {
	path, err := keptPath(loop)
	if err != nil {
		return nil
	}
	var limits []string
	body, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(body, &limits) != nil {
		return nil
	}
	return limits
}
