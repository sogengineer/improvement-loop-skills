//declscope:core

package makework

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
)

const statusName = "film/status.json"

var steps = []string{"reading", "script", "voice", "drawing", "rendering"}

// WHY: 画面に出すだけの値。手順のたびに状態のファイルを書き換えるとロックを取る操作が増える
type Progress struct {
	Step      string `json:"step"`
	StartedAt int64  `json:"startedAt"`
}

// WHY: どちらも作る側が書ける場所なので、外を指すリンクは読まず、「できた」の照らしにも使わない
func (s *Studio) Progress(id string) *Progress {
	jobs := store{dir: s.root}
	// WHY: 注文のファイルは番号ごとに1度だけ書くので、続きを作っても始めた時刻が変わらない
	order, ok := jobs.inside(id, orderName)
	if !ok {
		return nil
	}
	info, err := os.Stat(order)
	if err != nil {
		return nil
	}
	return &Progress{Step: jobs.step(id), StartedAt: info.ModTime().UnixMilli()}
}

// WHY: 作業を始めるまでファイルは無いので、読めないときと知らない字は初めの手順にする
func (s store) step(id string) string {
	var status struct {
		Step string `json:"step"`
	}
	path, ok := s.inside(id, filepath.FromSlash(statusName))
	if !ok {
		return steps[0]
	}
	raw, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(raw, &status) != nil || !slices.Contains(steps, status.Step) {
		return steps[0]
	}
	return status.Step
}
