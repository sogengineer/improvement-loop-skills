//declscope:core

package stepcli

import (
	"os"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func guardEntries(t *testing.T) []domain.Entry {
	end := func(at int64, lane string, id domain.StepID, slice string, d domain.GateDecision, raw string) domain.Entry {
		theme := ""
		if lane != "r1" {
			theme = "t"
		}
		e, err := domain.NewJudgedEntry(domain.NewStamp(domain.Instant(at), 1, lane, at), domain.NewRun(id, domain.NewTarget(theme, slice), 1), d, false, raw)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	return []domain.Entry{domain.NewLoopStartedEntry(0, "go-2", "d", 1),
		end(1, "r1", domain.StepIntake, "", domain.GatePass, `{"intake":{"requests":[{"id":"q","title":"q","source":"human","score":1,"verdict":"adopt","theme":"t"}]}}`),
		end(2, "r1/t", domain.StepDesign, "", domain.GatePass, `{"design":{"document":"d","premises":[],"criteria":[{"id":"c1","text":"x","verify":"y"}],"slices":[{"id":"s1","title":"s","files":["a.go"],"criteria":["c1"]}]}}`),
		end(3, "r1/t/s1", domain.StepImplement, "s1", domain.GatePass, `{"implement":{"commits":["c"],"files":["a.go"],"merged":true,"handoff":{"files":[],"criteria_met":[]}}}`),
		end(4, "r1/t", domain.StepCheck, "", domain.GatePass, `{"check":{"tree":"T","passed":true}}`),
		end(5, "r1/t", domain.StepReview, "", domain.GateBack, `{"review":{"findings":[{"id":"f1","severity":"high","location":"a.go","evidence":"e","text":"壊れる"}]}}`)}
}

func TestTheGuardCommandTurnsOnTheGuardAndItsAskInTheReviewFix(t *testing.T) {
	for _, guarded := range []bool{true, false} {
		loop, project := t.TempDir(), t.TempDir()
		text := "reports-dir: /r\nproject-dir: " + project + "\ncheck-command: 'true'\n"
		if guarded {
			text += "harness:\n  guard-test-command: 'go test -run <name> ./...'\n"
		}
		if err := os.WriteFile(settings.Pinned(loop), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		d, err := productionDeps(shape.Order{Loop: loop, Project: project})
		if err != nil {
			t.Fatal(err)
		}
		brief, err := d.RenderBrief(domain.StepImplement, wrap.BriefInputs{Order: shape.Order{Round: 1, Lane: "r1/t", Theme: "t", Step: domain.StepImplement, Attempt: 1},
			Entries: guardEntries(t)})
		asks := strings.Contains(brief, "replies の guard に試験のファイル")
		if err != nil || d.Guarded != guarded || asks != guarded || !strings.Contains(brief, "レビューの直し") {
			t.Fatalf("設定 %v: 確かめ %v・求め %v %v\n%s", guarded, d.Guarded, asks, err, brief)
		}
	}
}

func TestTheLintCommandAddsTheRuleAskOnlyOnTopOfTheTestGuard(t *testing.T) {
	for _, c := range []struct{ test, lint, paths bool }{{true, true, true}, {true, true, false}, {true, false, true}, {false, true, true}, {false, false, false}} {
		loop, project := t.TempDir(), t.TempDir()
		text := "reports-dir: /r\nproject-dir: " + project + "\ncheck-command: 'true'\nharness:\n"
		if c.test {
			text += "  guard-test-command: 'go test -run <name> ./...'\n"
		}
		if c.lint {
			text += "  guard-lint-command: 'npx eslint .'\n"
		}
		if c.paths {
			text += "  guard-lint-paths: [eslint.config.js, eslint-rules/]\n"
		}
		if err := os.WriteFile(settings.Pinned(loop), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		d, err := productionDeps(shape.Order{Loop: loop, Project: project})
		if err != nil {
			t.Fatal(err)
		}
		brief, err := d.RenderBrief(domain.StepImplement, wrap.BriefInputs{Order: shape.Order{Round: 1, Lane: "r1/t", Theme: "t", Step: domain.StepImplement, Attempt: 1},
			Entries: guardEntries(t)})
		asksTest, asksLint := strings.Contains(brief, "replies の guard に試験のファイル"), strings.Contains(brief, "replies の lint に規則の名")
		if err != nil || d.Guarded != c.test || asksTest != c.test || asksLint != (c.test && c.lint && c.paths) {
			t.Fatalf("設定 %+v: 確かめ %v・試験を求め %v・規則を求め %v %v\n%s", c, d.Guarded, asksTest, asksLint, err, brief)
		}
		if asksLint && (!strings.Contains(brief, "eslint.config.js・eslint-rules/") || !strings.Contains(brief, "files の外でも")) {
			t.Fatalf("lint の規則を求める依頼文が、規則と設定の場所と、宣言の外でも触ってよいことを書かない（独立レビューの lint の指摘8）\n%s", brief)
		}
	}
}
