package binary

import (
	"fmt"
	"os"

	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
)

type watch struct {
	path  string
	start os.FileInfo
}

func NewWatch(path string) (application.BinaryPort, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("自分の実行ファイルを読めない: %w", err)
	}
	return &watch{path: path, start: info}, nil
}

// WHY: 置き換えの途中で一時的に無いときは、置き換わったとみなさない（次の回りで見直す）
func (w *watch) Replaced() bool {
	now, err := os.Stat(w.path)
	return err == nil && !os.SameFile(w.start, now)
}
