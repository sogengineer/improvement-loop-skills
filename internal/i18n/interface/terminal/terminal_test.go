//declscope:core

package terminal_test

import (
	"bytes"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/interface/terminal"
)

func TestEveryLineIsSpokenInTheChosenLanguage(t *testing.T) {
	var out, errOut bytes.Buffer
	japanese := terminal.New(&out, &errOut, message.Japanese)
	for _, term := range []terminal.Terminal{japanese.In(message.English), japanese} {
		term.Say(message.New("できた", "Done"))
		term.Ask(message.New("作りますか？ ", "Create it? "))
		term.Warn(message.New("遅れている", "Behind"))
		term.Fail(message.Errorf("読めない", "Cannot read"))
	}
	if got := out.String(); got != "Done\nCreate it? できた\n作りますか？ " {
		t.Errorf("標準出力 %q", got)
	}
	if got := errOut.String(); got != "Behind\nCannot read\n遅れている\n読めない\n" {
		t.Errorf("標準エラー %q", got)
	}
}
