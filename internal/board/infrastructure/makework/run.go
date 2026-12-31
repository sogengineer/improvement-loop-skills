//declscope:core

package makework

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

const runPrefix = "work-"

// WHY: 動画のフォルダは番号で決まり改名できないので、エージェントが書く場所をこの中に分ける
func (s store) run(id string) (string, int) {
	latest := 0
	entries, _ := os.ReadDir(s.Dir(id)) // WHY: 読めないときは作業の場所がまだ無いとみなし、次の操作が誤りを返す
	for _, entry := range entries {
		if text, ok := strings.CutPrefix(entry.Name(), runPrefix); ok {
			if n, err := strconv.Atoi(text); err == nil {
				latest = max(latest, n)
			}
		}
	}
	return filepath.Join(s.Dir(id), runPrefix+strconv.Itoa(max(latest, 1))), latest
}

// WHY: 作業の場所を外へ移して残った子は止められないので、書けた場所を改名して書けなくする
func (s store) seal(id string) error {
	old, n := s.run(id)
	if n == 0 {
		return nil
	}
	next := filepath.Join(s.Dir(id), runPrefix+strconv.Itoa(n+1))
	if err := os.Rename(old, next); err != nil {
		return message.Errorf("作業の場所を移せない: %w", "cannot move the work folder: %w", err)
	}
	// WHY: pnpm の部品は前の場所を控えていて、残すと次の導入が人の確認を待って止まる
	if err := os.RemoveAll(filepath.Join(next, "film", "node_modules")); err != nil {
		return message.Errorf("前の部品を消せない: %w", "cannot remove the previous packages: %w", err)
	}
	return nil
}

func (s store) renew(id string) error {
	if err := s.seal(id); err != nil {
		return err
	}
	run, n := s.run(id)
	if n > 0 {
		return nil
	}
	if err := os.MkdirAll(filepath.Join(run, "tmp"), ownerOnly); err != nil {
		return message.Errorf("作業の場所を作れない: %w", "cannot create the work folder: %w", err)
	}
	return nil
}

func (s store) Forget(id string) error {
	run, _ := s.run(id)
	if err := os.Remove(filepath.Join(run, reportName)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return message.Errorf("前の結果を消せない: %w", "cannot remove the previous result: %w", err)
	}
	return nil
}
