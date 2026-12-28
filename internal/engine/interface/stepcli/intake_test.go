//declscope:core

package stepcli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestTheIntakeBriefAsksForCandidatesWhenTheInboxIsShort(t *testing.T) {
	brief := intakeBrief(t, "harness:\n  areas: [apps/web, apps/worker]\n", 0)
	for _, want := range []string{"## 候補の洗い出し", "この周に足す要求: 候補の洗い出し・市場の調べ・成長施策の要求票", "候補を探す範囲: apps/web、apps/worker"} {
		if !strings.Contains(brief, want) {
			t.Fatalf("依頼文に %q が無い:\n%s", want, brief)
		}
	}
	if full := intakeBrief(t, "", 2); !strings.Contains(full, "この周に足す要求: なし") {
		t.Fatalf("人の要求が採用枠を満たすのに、AI の要求を求めた:\n%s", full)
	}
	if off := intakeBrief(t, "harness:\n  disable: [growth]\n", 0); !strings.Contains(off, "この周に足す要求: 候補の洗い出し・市場の調べ\n") {
		t.Fatalf("設定で外した成長施策を求めた:\n%s", off)
	}
}

func intakeBrief(t *testing.T, extra string, inbox int) string {
	t.Helper()
	loop, project, requests := t.TempDir(), t.TempDir(), t.TempDir()
	for i := 0; i < inbox; i++ {
		if err := os.WriteFile(filepath.Join(requests, string(rune('a'+i))+".md"), []byte("困りごと"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	text := "reports-dir: /r\nrequests-dir: " + requests + "\nproject-dir: " + project + "\ncheck-command: 'true'\nthemes-per-round: 2\n" +
		"market-topics:\n  - 分野: AI\n    見るもの: 発表\n" + extra
	if err := os.WriteFile(settings.Pinned(loop), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := productionDeps(shape.Order{Loop: loop, Project: project})
	if err != nil {
		t.Fatal(err)
	}
	brief, err := d.RenderBrief(domain.StepIntake, wrap.BriefInputs{Order: shape.Order{Round: 1, Lane: "r1", Step: domain.StepIntake, Attempt: 1}})
	if err != nil {
		t.Fatal(err)
	}
	return brief
}
