//declscope:core

package boardrecord

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/pullflow"
	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/userstate"
)

type jsonl struct{}

func New() pullflow.Record { return jsonl{} }

type line struct {
	At     int64      `json:"at"`
	Repo   string     `json:"repo"`
	Number int        `json:"number"`
	Kind   pulls.Kind `json:"kind"`
	Base   string     `json:"base"`
	Head   string     `json:"head"`
	Patch  string     `json:"patch"`
}

func recordPath() (string, error) {
	dir, err := userstate.Dir()
	if err != nil {
		return "", message.Errorf("ボードの記録の場所を引けない: %w", "Cannot resolve where the Loop Board record is: %w", err)
	}
	return filepath.Join(dir, "board.jsonl"), nil
}

// WHY: 読めない行で全部を落とすと、途中で切れた1行のせいで Approve も取り消しも読めなくなる
func (jsonl) Marks() ([]pulls.Mark, error) {
	path, err := recordPath()
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, message.Errorf("ボードの記録を読めない: %w", "Cannot read the Loop Board record: %w", err)
	}
	var out []pulls.Mark
	for _, text := range strings.Split(string(raw), "\n") {
		var l line
		if json.Unmarshal([]byte(text), &l) != nil || l.Kind != pulls.KindApprove && l.Kind != pulls.KindWithdraw {
			continue
		}
		out = append(out, pulls.NewMark(domain.Instant(l.At), l.Repo, l.Number, l.Kind, l.Head, l.Patch).Into(l.Base))
	}
	return out, nil
}

func (jsonl) Append(m pulls.Mark) error {
	path, err := recordPath()
	if err != nil {
		return err
	}
	raw, err := json.Marshal(line{At: int64(m.At()), Repo: m.Repo(), Number: m.Number(), Kind: m.Kind(), Base: m.Base(), Head: m.Head(), Patch: m.Patch()})
	if err != nil {
		return message.Errorf("ボードの記録の行を組み立てられない: %w", "Cannot assemble a Loop Board record line: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return message.Errorf("ボードの記録のフォルダを作れない: %w", "Cannot create the Loop Board record folder: %w", err)
	}
	lock, err := oslock.Hold(path + ".lock")
	if err != nil {
		return err
	}
	defer func() {
		_ = lock.Close() // WHY: 閉じられなくても、プロセスが終われば OS がロックを外す
	}()
	if err := appendLine(path, raw); err != nil {
		return message.Errorf("ボードの記録を書けない: %w", "Cannot write the Loop Board record: %w", err)
	}
	return nil
}

// WHY: 途中で切れた行の後ろに続けて書くと、新しい行まで読めなくなる
func appendLine(path string, raw []byte) (failed error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		failed = errors.Join(failed, f.Close())
	}()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	var out []byte
	if size := info.Size(); size > 0 {
		last := []byte{0}
		if _, err := f.ReadAt(last, size-1); err != nil {
			return err
		}
		if last[0] != '\n' {
			out = []byte{'\n'}
		}
	}
	if _, err := f.Write(append(append(out, raw...), '\n')); err != nil {
		return err
	}
	return f.Sync()
}
