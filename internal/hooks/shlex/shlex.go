// WHY: 語の分け方が変わるとフックの判定が変わるので、Python の shlex.split と同じに分ける
package shlex

import "errors"

var (
	ErrNoClosingQuotation = errors.New("no closing quotation")
	ErrNoEscapedCharacter = errors.New("no escaped character")
)

func isSpace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\r' || r == '\n'
}

func Split(s string) ([]string, error) {
	runes := []rune(s)
	pos := 0
	var words []string
	for {
		word, ok, err := next(runes, &pos)
		if err != nil {
			return nil, err
		}
		if !ok {
			return words, nil
		}
		words = append(words, word)
	}
}

func next(runes []rune, pos *int) (string, bool, error) {
	const (
		space = iota
		word
		single
		double
		escape
	)
	state, escaped := space, word
	quoted := false
	var token []rune
	for {
		var ch rune
		eof := *pos >= len(runes)
		if !eof {
			ch = runes[*pos]
			*pos++
		}
		switch state {
		case space:
			switch {
			case eof:
				return string(token), quoted || len(token) > 0, nil
			case isSpace(ch):
				continue
			case ch == '\\':
				escaped, state = word, escape
			case ch == '\'':
				state = single
			case ch == '"':
				state = double
			default:
				token, state = append(token, ch), word
			}
		case single, double:
			quoted = true
			switch {
			case eof:
				return "", false, ErrNoClosingQuotation
			case (state == single && ch == '\'') || (state == double && ch == '"'):
				state = word
			case state == double && ch == '\\':
				escaped, state = double, escape
			default:
				token = append(token, ch)
			}
		case escape:
			if eof {
				return "", false, ErrNoEscapedCharacter
			}
			if escaped == double && ch != '\\' && ch != '"' {
				token = append(token, '\\')
			}
			token, state = append(token, ch), escaped
		case word:
			switch {
			case eof:
				return string(token), quoted || len(token) > 0, nil
			case isSpace(ch):
				if quoted || len(token) > 0 {
					return string(token), true, nil
				}
				state = space
			case ch == '\'':
				state = single
			case ch == '"':
				state = double
			case ch == '\\':
				escaped, state = word, escape
			default:
				token = append(token, ch)
			}
		}
	}
}
