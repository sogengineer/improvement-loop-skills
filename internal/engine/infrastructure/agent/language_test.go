//declscope:core

package agent

import (
	"errors"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

func TestAnAgentFailureSpeaksBothLanguages(t *testing.T) {
	exit := errors.New("exit status 1")
	for _, c := range []struct {
		runErr error
		ja, en string
	}{
		{nil, "エージェントが失敗した: エージェントが誤りで終わった", "The agent failed: The agent ended with an error"},
		{exit, "エージェントが失敗した: exit status 1", "The agent failed: exit status 1"},
	} {
		err := classify("", nil, c.runErr)
		got := message.FromError(err)
		if got.In(message.Japanese) != c.ja || got.In(message.English) != c.en {
			t.Errorf("%q・%q（期待 %q・%q）", got.In(message.Japanese), got.In(message.English), c.ja, c.en)
		}
		if c.runErr != nil && !errors.Is(err, c.runErr) {
			t.Errorf("原因まで届かない: %v", err)
		}
	}
}
