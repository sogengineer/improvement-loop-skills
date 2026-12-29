//declscope:core

package engine

import (
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/reply"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestTheReplyCheckTakesTheDocumentPathOfTheSameThemeOnly(t *testing.T) {
	mine := DesignDocument(shape.Order{Loop: "/loop", Round: 1, Theme: "t"})
	other := DesignDocument(shape.Order{Loop: "/loop", Round: 1, Theme: "u"})
	for document, taken := range map[string]bool{mine: true, other: false} {
		body := "```loop-result\n" + `{"design":{"document":"` + document + `","premises":[],"criteria":[{"id":"c","text":"t","verify":"v"}],"slices":[{"id":"s","title":"s","files":["a.go"],"criteria":["c"]}]}}` + "\n```"
		if _, problems := reply.CheckAt(mine, "", message.Japanese)(domain.StepDesign, body); (len(problems) == 0) != taken {
			t.Errorf("%s: %v", document, problems)
		}
	}
}
