//declscope:core

package wrap

import (
	"encoding/json"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: 押し上げていない公開の先頭を公開済みと読むと、何もしていない PR を断り続ける
func TestOnlyAPublishThatPushedMovesThePublishedHead(t *testing.T) {
	publish := func(lane string, gate domain.GateDecision, raw string) domain.Entry {
		e, err := domain.NewJudgedEntry(domain.NewStamp(1, 1, lane, 1), domain.NewRun(domain.StepPublish, domain.NewTarget("t", ""), 1), gate, false, raw)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	outcome := func(p result.Publish) string {
		raw, err := json.Marshal(result.Step{Publish: &p})
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	old := publish("r1/t", domain.GatePass, `{"publish":{"number":7,"state":"draft","head":"old","main_head":"m","tree":"w"}}`)
	for name, c := range map[string]struct {
		lane    string
		gate    domain.GateDecision
		state   string
		refused string
		pushed  bool
	}{
		"通した（draft）":        {"r1/t", domain.GatePass, "draft", "", true},
		"通した（open）":         {"r1/t", domain.GatePass, "open", "", true},
		"CI の落ち":            {"r1/t", domain.GateBack, "draft", CIRefusal + "check", true},
		"CI が終わらない":         {"r1/t", domain.GateRedo, "draft", ciUnfinished + "40 分", true},
		"コミットが足された":         {"r1/t", domain.GateRedo, "draft", movedRefusal, true},
		"main の取り込みのレーン":    {"r1/t/main-1", domain.GatePass, "open", "", true},
		"木が変わって検査へ戻った":      {"r1/t", domain.GateBack, "draft", "", false},
		"衝突":                {"r1/t", domain.GateBack, "draft", ConflictRefusal + "a.go", false},
		"PR の前の検査の落ち":       {"r1/t", domain.GateBack, "draft", PrePublishRefusal + "落ちた", false},
		"出し口の断り":            {"r1/t", domain.GateRedo, "draft", "保護ブランチ", false},
		"閉じた PR を通して閉じた":    {"r1/t", domain.GatePass, "closed", "", false},
		"マージ済みの PR を通して閉じた": {"r1/t", domain.GatePass, "merged", "", false},
		"ほかのテーマ":            {"r1/u", domain.GatePass, "draft", "", false},
	} {
		want := "old"
		if c.pushed {
			want = "new"
		}
		got := lastPushed([]domain.Entry{old, publish(c.lane, c.gate, outcome(result.Publish{State: c.state, Head: "new", Refused: c.refused}))}, "r1/t/main-2")
		if got.Head != want {
			t.Errorf("%s: 公開済みの先頭 %q（欲しいのは %q）", name, got.Head, want)
		}
	}
}
