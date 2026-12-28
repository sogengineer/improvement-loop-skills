package runlog

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
)

type logFile struct {
	path  string
	clock application.Clock
	also  io.Writer
}

func NewLog(path string, clock application.Clock, also io.Writer) application.LogPort {
	return logFile{path: path, clock: clock, also: also}
}

func (l logFile) Line(text string) {
	row := fmt.Sprintf("%s %s\n", time.UnixMilli(int64(l.clock.Now())).UTC().Format(time.RFC3339), text)
	_, _ = io.WriteString(l.also, row) // WHY: 写す先は見るためだけで、書けなくてもログのファイルに残る
	if err := os.MkdirAll(filepath.Dir(l.path), 0o700); err != nil {
		return
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer func() {
		_ = f.Close() // WHY: ログを閉じられないことは、ランナーの進みを止める理由にしない
	}()
	_, _ = f.WriteString(row) // WHY: ログを書けないことは、ランナーの進みを止める理由にしない
}
