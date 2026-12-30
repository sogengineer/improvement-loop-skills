//declscope:core

package message

import (
	"errors"
	"fmt"
	"strings"
)

type Language string

const (
	Japanese Language = "ja"
	English  Language = "en"
)

// WHY: OS と端末は ja-JP・ja_JP.UTF-8 のように地域や字の組を付けて返し、そのまま比べるとどの言葉にも当たらない
func NewLanguage(tag string) (Language, bool) {
	for _, l := range []Language{Japanese, English} {
		if rest, ok := strings.CutPrefix(strings.ToLower(tag), string(l)); ok && (rest == "" || strings.ContainsAny(rest[:1], "-_.@")) {
			return l, true
		}
	}
	return "", false
}

type Text struct{ ja, en string }

func New(ja, en string, args ...any) Text {
	return Text{ja: fmt.Sprintf(ja, spoken(Japanese, args)...), en: fmt.Sprintf(en, spoken(English, args)...)}
}

// WHY: New は2つの文に同じ引数を埋めるので、言語ごとに中身の違う組み立て済みの字は渡せない
func Rendered(ja, en string) Text {
	return Text{ja: ja, en: en}
}

func FromError(err error) Text {
	return Text{ja: err.Error(), en: inEnglish(err).Error()}
}

func (t Text) In(l Language) string {
	if l == English {
		return t.en
	}
	return t.ja
}

// WHY: Error() の字をそのまま記録する呼び手に選んだ言語の字を渡す。errors.Is は元の誤りに届く
type localized struct {
	error
	language Language
}

func (l localized) Error() string { return FromError(l.error).In(l.language) }

func (l localized) Unwrap() error { return l.error }

func Localize(err error, language Language) error {
	return localized{error: err, language: language}
}

type pair struct {
	error
	en error
}

func (p *pair) Unwrap() error { return p.error }

func Errorf(ja, en string, args ...any) error {
	return &pair{error: fmt.Errorf(ja, spoken(Japanese, args)...), en: fmt.Errorf(en, spoken(English, args)...)}
}

func inEnglish(err error) error {
	var p *pair
	// WHY: 組でない誤りが外から包んでいるときに内側の英語だけを出すと、包んだ側の説明が落ちる
	if errors.As(err, &p) && errors.Is(p, err) {
		return p.en
	}
	return err
}

func spoken(l Language, args []any) []any {
	out := make([]any, len(args))
	for i, arg := range args {
		out[i] = arg
		switch x := arg.(type) {
		case Text:
			out[i] = x.In(l)
		case error:
			// WHY: 日本語の側は組のまま包まないと、errors.Is が文の組で作った誤りに届かない
			if l == English {
				out[i] = inEnglish(x)
			}
		}
	}
	return out
}
