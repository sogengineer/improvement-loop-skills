//declscope:namespace templates

package templates

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/brief"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestTheRoomIsToldOnlyToTheDesignWithABudgetCommand(t *testing.T) {
	const room = "- lines（行数）: 今の値 1 / 上限 10 / 残り 9"
	for _, formal := range []string{"", "/formal"} {
		render := func(id domain.StepID, table string) string {
			in := brief.Inputs{Templates: New(), Round: 1, Theme: "theme-a", Attempt: 1, ReplyPath: "reply.md", Room: table, FormalDir: formal}
			text, err := brief.Render(id, in)
			if err != nil {
				t.Fatalf("%s: %v", id, err)
			}
			return text
		}
		unset, set := render(domain.StepDesign, ""), render(domain.StepDesign, room)
		for _, want := range []string{"## 上限の残り", room, `"growth"?`, "欄は省かない"} {
			if !strings.Contains(set, want) || strings.Contains(unset, want) {
				t.Errorf("形式検証 %q: 設定のあるときだけ %q を書く", formal, want)
			}
		}
		if strings.Count(set, "\n\n\n") != strings.Count(unset, "\n\n\n") || strings.Contains(set, "{{") {
			t.Errorf("形式検証 %q: 空行が増えたか、差し込み口が残った", formal)
		}
	}
}
