package reply

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
)

var extractBlockPattern = regexp.MustCompile("(?s)```loop-result[ \\t]*\\n(.*?)\\n```")

// WHY: 数は json.Number で読む。整数と小数を見分け、大きな数も丸めずに result.Step へ写すため
//
//declscope:shared
func extractReply(reply string) (map[string]any, error) {
	blocks := extractBlockPattern.FindAllStringSubmatch(reply, -1)
	if len(blocks) == 0 {
		return nil, errors.New("返答に loop-result の囲みが無い（囲みの始まりの行は ```loop-result、終わりの行は ``` にする。<loop-result> のタグは読まない）")
	}
	decoder := json.NewDecoder(bytes.NewReader([]byte(blocks[len(blocks)-1][1])))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, fmt.Errorf("loop-result の囲みが JSON として読めない: %w", err)
	}
	body, ok := value.(map[string]any)
	if !ok {
		return nil, errors.New("loop-result の囲みが JSON のオブジェクトでない")
	}
	return body, nil
}
