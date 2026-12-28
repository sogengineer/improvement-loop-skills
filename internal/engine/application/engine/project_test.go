//declscope:core

package engine

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestEachStepGetsOnlyItsProjectSettings(t *testing.T) {
	p := Project{Summary: "家計簿のアプリ", Value: "使ったお金が分かる", Legal: []Pair{{"明細のデータ", "外に出ないか"}},
		Verify: "/v/SKILL.md", TestCommand: "t <name>", AgentsFile: "AGENTS.md", Market: []Pair{{"AI", "発表"}}}
	intake := p.section(domain.StepIntake)
	for _, want := range []string{"製品: 家計簿のアプリ", "| 事業の核 | この要求は、事業の核（使ったお金が分かる）に直接関わるか |", "| 利用者の困りごと |", "| AI | 発表 |"} {
		if !strings.Contains(intake, want) {
			t.Fatalf("要求の採否に %q が無い:\n%s", want, intake)
		}
	}
	if d := p.section(domain.StepDesign); !strings.Contains(d, "| 明細のデータ | 外に出ないか |") || !strings.Contains(d, "作業の指示: AGENTS.md") {
		t.Fatalf("要件と設計:\n%s", d)
	}
	if a := p.section(domain.StepAccept); !strings.Contains(a, "/v/SKILL.md") || strings.Contains(a, "家計簿") {
		t.Fatalf("受け入れ:\n%s", a)
	}
	if r := p.section(domain.StepRetro); r != "" {
		t.Fatalf("振り返りに設定が入った: %q", r)
	}
}
