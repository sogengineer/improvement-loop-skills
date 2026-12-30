//declscope:core

package agentsettings

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

// WHY: 同じ鍵が2回ある JSON は、黙って後の値を採らず読めないものにする（書き戻すと前の値が消えるため）。数は JSON の字のまま持つので、書き戻しで桁が変わらない
func parse(raw []byte, path string) (map[string]any, error) {
	if raw == nil {
		return map[string]any{}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	value, err := parseValue(dec)
	if err == nil {
		if _, tail := dec.Token(); !errors.Is(tail, io.EOF) {
			err = message.Errorf("JSON の後に余りがある", "Extra data after the JSON")
		}
	}
	if err != nil {
		return nil, atPath(path, err)
	}
	obj, ok := value.(map[string]any)
	if !ok {
		return nil, message.Errorf("%s: JSON の物でない", "%s: not a JSON object", path)
	}
	return obj, nil
}

func parseValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	delim, isDelim := tok.(json.Delim)
	if !isDelim {
		return tok, nil
	}
	if delim == '[' {
		list := []any{}
		for dec.More() {
			item, err := parseValue(dec)
			if err != nil {
				return nil, err
			}
			list = append(list, item)
		}
		_, err := dec.Token()
		return list, err
	}
	obj, seen, repeated := map[string]any{}, map[string]bool{}, []string{}
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := keyTok.(string)
		if seen[key] && !slices.Contains(repeated, key) {
			repeated = append(repeated, key)
		}
		seen[key] = true
		if obj[key], err = parseValue(dec); err != nil {
			return nil, err
		}
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if len(repeated) > 0 {
		slices.Sort(repeated)
		return nil, refuse(errDuplicateKeys, message.New("同じ鍵が2回ある: %s", "The same key appears twice: %s", strings.Join(repeated, ", ")))
	}
	return obj, nil
}

func encode(data map[string]any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(data); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
