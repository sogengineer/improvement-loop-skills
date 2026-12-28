//declscope:namespace wording

package wording_test

import (
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/wording"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestEveryRecordValueHasAName(t *testing.T) {
	for _, id := range domain.StepIDs() {
		if wording.Step(id) == wording.Unnamed {
			t.Errorf("ステップ %s に名前が無い", id)
		}
	}
	loop := map[domain.EscalationCause]bool{domain.RestartBurst: true, domain.PreflightDenied: true, domain.UnreadableLines: true}
	for _, cause := range domain.EscalationCauses() {
		stuck := wording.NewStuck(cause, domain.StepCheck, domain.NoReply, 3, false)
		if !loop[cause] && (stuck.Title() == wording.Unnamed || stuck.What() == "" || stuck.Retry() == "") {
			t.Errorf("エスカレーション %s の文が無い", cause)
		}
		if wording.Stop(cause) == "" {
			t.Errorf("ループ全体の停止 %s の文が無い", cause)
		}
	}
	for _, reason := range domain.Reasons() {
		if got := wording.NewStuck(domain.LimitReached, domain.StepCheck, reason, 3, false).What(); got == "3回試しました。" {
			t.Errorf("終了理由 %s の文が無い", reason)
		}
	}
}

func TestModelsAndUnknownValues(t *testing.T) {
	for name, want := range map[string]string{"claude-opus-4-8": "Opus", "sonnet": "Sonnet", "Haiku": "Haiku", "fable": "Fable", "codex": "Codex", "": "名前の無いモデル", "gpt": "名前の無いモデル"} {
		if got := wording.Model(name); got != want {
			t.Errorf("%q は %q", name, got)
		}
	}
	if wording.Step("x") != wording.Unnamed || wording.NewStuck("x", "x", "", 0, false).Title() != wording.Unnamed {
		t.Error("知らない値は名前の無い状態と出す")
	}
}

func TestCleanDropsSymbols(t *testing.T) {
	for in, want := range map[string]string{
		"保存を速くする（src/save.ts）": "保存を速くする",
		"保存 (x.md) の直し":        "保存  の直し",
		"src/save.ts を直す":      "… を直す",
		"WebRTC の接続（通話）":       "WebRTC の接続（通話）",
		"（internal/a.go）":      "題の無いもの",
		"3f9a2c1 を戻す":          "… を戻す",
		"外側（内側（a.go）の外）を残す":    "外側（内側の外）を残す",
	} {
		if got := wording.Clean(in); got != want {
			t.Errorf("%q → %q（期待 %q）", in, got, want)
		}
	}
}
