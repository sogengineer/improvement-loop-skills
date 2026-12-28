//declscope:core

package logfile

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/userstate"
)

const limit = 1 << 20

type stamped struct {
	file *os.File
}

// WHY: 誤りの文は時刻を持たないので、付けないと、いつの起動の物かが分からない
func Stamped(file *os.File) io.Writer { return stamped{file} }

func (s stamped) Write(line []byte) (int, error) {
	at := time.UnixMilli(int64(clock.Now())).UTC().Format(time.RFC3339)
	if _, err := fmt.Fprintf(s.file, "%s %s", at, line); err != nil {
		return 0, err
	}
	return len(line), nil
}

func Open() (*os.File, error) {
	state, err := userstate.Dir()
	if err != nil {
		return nil, fmt.Errorf("記録の場所を引けない: %w", err)
	}
	path := filepath.Join(state, "app.log")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("記録のフォルダを作れない: %w", err)
	}
	flags := os.O_CREATE | os.O_APPEND | os.O_WRONLY
	// WHY: リンクをたどって大きさを見ると、記録でない別のファイルを空にする
	info, err := os.Lstat(path)
	switch {
	case err == nil && info.Size() > limit:
		flags |= os.O_TRUNC
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("記録を調べられない: %w", err)
	}
	return os.OpenFile(path, flags, 0o600)
}
