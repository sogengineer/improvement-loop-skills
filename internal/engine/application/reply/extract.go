package reply

import (
	"bytes"
	"encoding/json"
	"regexp"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

var extractBlockPattern = regexp.MustCompile("(?s)```loop-result[ \\t]*\\n(.*?)\\n```")

// WHY: 数は json.Number で読む。整数と小数を見分け、大きな数も丸めずに result.Step へ写すため
//
//declscope:shared
func extractReply(reply string) (map[string]any, error) {
	blocks := extractBlockPattern.FindAllStringSubmatch(reply, -1)
	if len(blocks) == 0 {
		return nil, message.Errorf("返答に loop-result の囲みが無い（囲みの始まりの行は ```loop-result、終わりの行は ``` にする。<loop-result> のタグは読まない）",
			"The reply has no loop-result block (open it with the line ```loop-result and close it with the line ```; a <loop-result> tag is not read)")
	}
	decoder := json.NewDecoder(bytes.NewReader([]byte(blocks[len(blocks)-1][1])))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, message.Errorf("loop-result の囲みが JSON として読めない: %w", "The loop-result block cannot be read as JSON: %w", err)
	}
	body, ok := value.(map[string]any)
	if !ok {
		return nil, message.Errorf("loop-result の囲みが JSON のオブジェクトでない", "The loop-result block is not a JSON object")
	}
	return body, nil
}

// WHY: 取り出せない返事と形の違いを、断りの文の字で見分けさせない
func ExtractReadable(text string) bool {
	_, err := extractReply(text)
	return err == nil
}
