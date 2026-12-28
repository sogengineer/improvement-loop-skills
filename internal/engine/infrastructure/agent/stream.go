//declscope:core

package agent

import (
	"encoding/json"
	"strings"
)

type tokens struct {
	Input       int64 `json:"input_tokens"`
	Output      int64 `json:"output_tokens"`
	CacheRead   int64 `json:"cache_read_input_tokens"`
	CacheCreate int64 `json:"cache_creation_input_tokens"`
}

type denial struct {
	Tool string `json:"tool_name"`
}

type finalLine struct {
	Type    string   `json:"type"`
	Result  string   `json:"result"`
	IsError bool     `json:"is_error"`
	Usage   tokens   `json:"usage"`
	Denials []denial `json:"permission_denials"`
}

func lastResult(output string) (finalLine, bool) {
	var found finalLine
	ok := false
	for _, l := range strings.Split(output, "\n") {
		var line finalLine
		if json.Unmarshal([]byte(strings.TrimSpace(l)), &line) == nil && line.Type == "result" {
			found, ok = line, true
		}
	}
	return found, ok
}

// WHY: 読んだコードや道具の結果の行を残すと、その中の「usage limit」を上限と取り違える
func plainText(output string) string {
	var kept []string
	for _, l := range strings.Split(output, "\n") {
		text := strings.TrimSpace(l)
		if !strings.HasPrefix(text, "{") {
			kept = append(kept, l)
			continue
		}
		var line struct {
			Type   string `json:"type"`
			Result string `json:"result"`
		}
		if json.Unmarshal([]byte(text), &line) == nil && (line.Type == "result" || line.Type == "system") {
			kept = append(kept, line.Result)
		}
	}
	return strings.Join(kept, "\n")
}
