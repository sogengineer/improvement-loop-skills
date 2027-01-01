//declscope:namespace wording

package wording_test

import (
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/wording"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const ja = message.Japanese

func TestEveryRecordValueHasAName(t *testing.T) {
	for _, l := range []message.Language{message.Japanese, message.English} {
		for _, id := range domain.StepIDs() {
			if wording.Step(id, l) == wording.Unnamed.In(l) {
				t.Errorf("ステップ %s に名前が無い（%s）", id, l)
			}
		}
		loop := map[domain.EscalationCause]bool{domain.RestartBurst: true, domain.PreflightDenied: true, domain.UnreadableLines: true}
		for _, cause := range domain.EscalationCauses() {
			stuck := wording.NewStuck(cause, domain.StepCheck, domain.NoReply, 3, false)
			if !loop[cause] && (stuck.Title(l) == wording.Unnamed.In(l) || stuck.What(l) == "" || stuck.Retry(l) == "") {
				t.Errorf("エスカレーション %s の文が無い（%s）", cause, l)
			}
			if wording.Stop(cause, l) == "" {
				t.Errorf("ループ全体の停止 %s の文が無い（%s）", cause, l)
			}
		}
		bare := wording.NewStuck(domain.LimitReached, domain.StepCheck, "", 3, false).What(l)
		for _, reason := range domain.Reasons() {
			if got := wording.NewStuck(domain.LimitReached, domain.StepCheck, reason, 3, false).What(l); got == bare {
				t.Errorf("終了理由 %s の文が無い（%s）", reason, l)
			}
		}
	}
}

func TestWhatIsLeftFollowsTheOccupiedExplanationOnly(t *testing.T) {
	for l, want := range map[message.Language]string{
		message.Japanese: "前の実行のプログラムが、作業の場所で動いたままです。",
		message.English:  "A program from the previous run is still running in the workspace.",
	} {
		stuck := wording.NewStuck(domain.Occupied, domain.StepCheck, "", 1, false)
		if got := stuck.WithNote("").What(l); got != want {
			t.Errorf("残りの無い古い記録の文が変わった: %q", got)
		}
		if got := stuck.WithNote("7:node").What(l); got != want+" 7:node" {
			t.Errorf("残りが説明の後ろに出ない: %q", got)
		}
		other := wording.NewStuck(domain.TokenLimit, domain.StepCheck, "", 1, false)
		if other.WithNote("7:node").What(l) != other.What(l) {
			t.Errorf("残りでないエスカレーションの説明に、記録の字を足した")
		}
	}
}

func TestModelsAndUnknownValues(t *testing.T) {
	for name, want := range map[string]string{"claude-opus-4-8": "Opus", "sonnet": "Sonnet", "Haiku": "Haiku", "fable": "Fable", "codex": "Codex", "": "名前の無いモデル", "gpt": "名前の無いモデル"} {
		if got := wording.ModelName(wording.Model(name), ja); got != want {
			t.Errorf("%q は %q", name, got)
		}
	}
	if wording.Step("x", ja) != wording.Unnamed.In(ja) || wording.NewStuck("x", "x", "", 0, false).Title(ja) != wording.Unnamed.In(ja) {
		t.Error("知らない値は名前の無い状態と出す")
	}
}

func TestCleanDropsSymbols(t *testing.T) {
	for in, want := range map[string]string{
		"保存を速くする（src/save.ts）":                  "保存を速くする",
		"保存 (x.md) の直し":                         "保存  の直し",
		"src/save.ts を直す":                       "… を直す",
		"WebRTC の接続（通話）":                        "WebRTC の接続（通話）",
		"（internal/a.go）":                       "題の無いもの",
		"3f9a2c1 を戻す":                           "… を戻す",
		"外側（内側（a.go）の外）を残す":                     "外側（内側の外）を残す",
		"Use and/or (yes/no) for Input/Output.": "Use and/or (yes/no) for Input/Output.",
		"src/and/or と and/or.go を消す":            "… と … を消す",
	} {
		if got := wording.Clean(in, ja); got != want {
			t.Errorf("%q → %q（期待 %q）", in, got, want)
		}
	}
}
