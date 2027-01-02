//declscope:namespace templates

package templates

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/brief"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
)

func TestEveryBriefCarriesThePrinciplesWhole(t *testing.T) {
	principles := strings.TrimRight(sampleOf(t, brief.PrinciplesTemplate), "\n")
	for _, row := range step.Table() {
		if row.Template() == "" {
			continue
		}
		text, err := brief.Render(row.ID(), agentInputs(row.ID()))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(text, "\n"+principles+"\n\n## 共通の決まり\n") {
			t.Errorf("%s の依頼文に、判断の原則の全文が無い", row.ID())
		}
	}
}
