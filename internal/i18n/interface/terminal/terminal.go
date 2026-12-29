//declscope:core

package terminal

import (
	"fmt"
	"io"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

type Terminal struct {
	out, err io.Writer
	language message.Language
}

func New(out, err io.Writer, l message.Language) Terminal {
	return Terminal{out: out, err: err, language: l}
}

func (t Terminal) In(l message.Language) Terminal {
	t.language = l
	return t
}

func (t Terminal) Say(text message.Text) { t.put(t.out, text.In(t.language)+"\n") }

func (t Terminal) Ask(question message.Text) { t.put(t.out, question.In(t.language)) }

func (t Terminal) Warn(text message.Text) { t.put(t.err, text.In(t.language)+"\n") }

func (t Terminal) Fail(err error) { t.Warn(message.FromError(err)) }

func (t Terminal) put(w io.Writer, line string) {
	_, _ = fmt.Fprint(w, line) // WHY: 書けないときは知らせる先が無く、終了コードで伝える
}
