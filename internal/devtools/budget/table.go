//declscope:core

// WHY: 知らない count の行を黙って飛ばすと、数え漏れたまま上限の検査が通る
package budget

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
)

const CutoverFrom = "cutover"

type Item struct {
	ID      string   `json:"id"`
	Label   string   `json:"label"`
	Limit   int      `json:"limit"`
	Count   string   `json:"count"`
	Of      string   `json:"of"`
	In      []string `json:"in"`
	Glob    string   `json:"glob"`
	Rows    []string `json:"rows"`
	Pattern string   `json:"pattern"`
	Days    int      `json:"days"`
	From    string   `json:"from"`
}

type Table struct {
	Version int    `json:"version"`
	About   string `json:"about"`
	Items   []Item `json:"items"`
}

var errTable = errors.New("予算の表を読めない")

func ReadTable(fsys fs.FS, rel string) (Table, error) {
	data, err := fs.ReadFile(fsys, rel)
	if err != nil {
		return Table{}, fmt.Errorf("%w: %w", errTable, err)
	}
	return DecodeTable(data)
}

func DecodeTable(data []byte) (Table, error) {
	var t Table
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&t); err != nil {
		return Table{}, fmt.Errorf("%w: %w", errTable, err)
	}
	seen := map[string]bool{}
	for _, it := range t.Items {
		if it.ID == "" || seen[it.ID] {
			return Table{}, fmt.Errorf("%w: id が空か重なっている（%q）", errTable, it.ID)
		}
		seen[it.ID] = true
		if _, ok := counters[it.Count]; !ok {
			return Table{}, fmt.Errorf("%w: 行 %s の count %q を知らない", errTable, it.ID, it.Count)
		}
		if it.From != "" && it.From != CutoverFrom {
			return Table{}, fmt.Errorf("%w: 行 %s の from %q を知らない", errTable, it.ID, it.From)
		}
	}
	return t, nil
}
