//declscope:core

package domain

import (
	"errors"
	"strings"
	"unicode/utf8"
)

const (
	titleRunes = 120
	bodyRunes  = 2000
)

var (
	ErrEmptyRequest = errors.New("困りごとの文が空")
	ErrLongRequest  = errors.New("困りごとの本文が2,000字を超える。短くしてから置く")
)

type Request struct{ title, body string }

func NewRequest(text string) (Request, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Request{}, ErrEmptyRequest
	}
	title, body, _ := strings.Cut(text, "\n")
	title, body = strings.TrimSpace(title), strings.TrimSpace(body)
	if runes := []rune(title); len(runes) > titleRunes {
		title, body = string(runes[:titleRunes-1])+"…", text
	}
	if utf8.RuneCountInString(body) > bodyRunes {
		return Request{}, ErrLongRequest
	}
	return Request{title: title, body: body}, nil
}

func (r Request) Title() string { return r.title }

func (r Request) Body() string { return r.body }
