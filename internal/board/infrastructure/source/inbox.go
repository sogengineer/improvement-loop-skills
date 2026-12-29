//declscope:core

package source

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

// WHY: 数秒おきに全部のループで読むので、頭だけを読む
const headBytes = 4096

func inboxOf(dir string) []boardview.Queued {
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []boardview.Queued
	for _, f := range files {
		if !boardview.RequestName(f.Name()) || !f.Type().IsRegular() {
			continue
		}
		file, err := os.Open(filepath.Join(dir, f.Name()))
		if err != nil {
			continue
		}
		info, statErr := file.Stat()
		head, err := io.ReadAll(io.LimitReader(file, headBytes))
		first, _, _ := strings.Cut(string(head), "\n")
		if errors.Join(statErr, err, file.Close()) != nil {
			continue
		}
		out = append(out, boardview.Queued{Name: f.Name(), Title: strings.TrimPrefix(first, "# "), At: info.ModTime().UnixMilli()})
	}
	slices.SortStableFunc(out, func(a, b boardview.Queued) int { return cmp.Compare(a.At, b.At) })
	return out
}

// WHY: エンジンが読むのはループを始めたときの写し。今の設定から引くと、置いた物が拾われないことがある
func (s *Source) Place(title, body string) error {
	pinned, err := s.pinned()
	if err != nil {
		return err
	}
	s.placing.Lock()
	defer s.placing.Unlock()
	return PlaceRequest(pinned.Requests, title, body)
}

func PlaceRequest(dir, title, body string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return message.Errorf("受け箱を作れない: %w", "Cannot create the request inbox: %w", err)
	}
	// WHY: 受け付けが書きかけを読まないように、. で始まる名に書き切ってから名を付ける
	draft, err := os.CreateTemp(dir, ".board-writing-*")
	if err != nil {
		return message.Errorf("要求を書けない: %w", "Cannot write the request: %w", err)
	}
	defer func() { _ = os.Remove(draft.Name()) }() // WHY: 残っても . で始まるので受け付けは読まない
	_, err = draft.WriteString("# " + title + "\n\n" + body + "\n")
	if err := errors.Join(err, draft.Close()); err != nil {
		return message.Errorf("要求を書けない: %w", "Cannot write the request: %w", err)
	}
	date := time.UnixMilli(int64(clock.Now())).UTC().Format(time.DateOnly)
	// WHY: Link は同じ名があると失敗するので上書きしない。取り消した番号も使い回さない
	for n := 1; ; n++ {
		file := fmt.Sprintf("%s-board-%d.md", date, n)
		if _, err := os.Lstat(filepath.Join(dir, "."+file)); !errors.Is(err, fs.ErrNotExist) {
			if err != nil {
				return err
			}
		} else if err := os.Link(draft.Name(), filepath.Join(dir, file)); !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
}

// WHY: 取り消した要求も残す。Rename は前の物を上書きするので、Link してから元の名を消す
func (s *Source) Cancel(name string) error {
	pinned, err := s.pinned()
	if err != nil {
		return err
	}
	s.placing.Lock()
	defer s.placing.Unlock()
	path := filepath.Join(pinned.Requests, name)
	info, err := os.Lstat(path)
	switch {
	case !boardview.RequestName(name) || err == nil && !info.Mode().IsRegular():
		return fs.ErrNotExist
	case err != nil:
		return err
	}
	if err := os.Link(path, filepath.Join(pinned.Requests, "."+name)); err != nil {
		return err
	}
	return os.Remove(path)
}
