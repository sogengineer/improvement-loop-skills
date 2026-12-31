//declscope:namespace templates

package templates

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/brief"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestTheRulesCommandIsToldOnlyWhenItIsSet(t *testing.T) {
	const command = "make rules"
	for _, c := range []struct {
		step  domain.StepID
		lines int
		wants []string
	}{
		{domain.StepImplement, 3, []string{"コミットの前に、次のコマンドも", "触ってよいファイルの中なら直す", "今の値・要る値"}},
		{domain.StepDesign, 1, []string{"それだけでこのコマンドが通る分け方"}},
	} {
		render := func(rules string) string {
			in := brief.Inputs{Templates: New(), Round: 1, Theme: "theme-a", Slice: "slice-1", Attempt: 1, ReplyPath: "reply.md", Rules: rules}
			if c.step == domain.StepImplement {
				in.Task = "スライスを実装する"
			}
			text, err := brief.Render(c.step, in)
			if err != nil {
				t.Fatalf("%s: %v", c.step, err)
			}
			return text
		}
		unset, set := render(""), render(command)
		for _, want := range append(c.wants, command) {
			if !strings.Contains(set, want) || strings.Contains(unset, want) {
				t.Errorf("%s: 設定のあるときだけ %q を書く", c.step, want)
			}
		}
		left := map[string]int{}
		for _, l := range strings.Split(set, "\n") {
			left[l]++
		}
		for _, l := range strings.Split(unset, "\n") {
			if left[l] == 0 {
				t.Errorf("%s: 設定の無いときの行が、あるときに無い %q", c.step, l)
			}
			left[l]--
		}
		added := 0
		for l, n := range left {
			if strings.TrimSpace(l) != "" {
				added += n
			}
		}
		if added != c.lines || strings.Contains(unset+set, "{{") {
			t.Errorf("%s: 足した行が %d（%d のはず）か、差し込み口が残った", c.step, added, c.lines)
		}
	}
}
