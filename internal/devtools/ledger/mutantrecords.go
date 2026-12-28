//declscope:core

package ledger

import (
	"os"
	"path/filepath"
)

func mutantRecords(root string) []Record {
	var out []Record
	entries, _ := os.ReadDir(filepath.Join(root, mutantDir)) // WHY: 読めない・無いフォルダは中身が無いものとして扱い、足りないことは別の検査（形・実在）が出す
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(root, mutantDir, e.Name()))
		if err != nil {
			continue
		}
		v, err := decodeJSON(string(data))
		obj, _ := v.(Record)
		items, _ := list(obj["mutants"])
		if err != nil {
			continue
		}
		for _, it := range items {
			if r, ok := it.(Record); ok {
				out = append(out, r)
			}
		}
	}
	return out
}
