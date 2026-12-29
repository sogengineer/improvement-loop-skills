//declscope:core

package boardview_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func refusedItems(handoffs []boardview.Handoff) (published, fixed []string) {
	for _, h := range handoffs {
		for _, g := range h.Sent {
			if g.Kind == "refused" {
				published = append(published, g.Items...)
			}
		}
		for _, g := range h.Received {
			if g.Kind == "fix" {
				fixed = append(fixed, g.Items...)
			}
		}
	}
	return published, fixed
}

func TestTheFixedWordsOfARefusalAreReadInEnglish(t *testing.T) {
	const moved = "PR に、ループの出していないコミットが足された。次の試行で取り込んで、検査からやり直す"
	const movedEnglish = "A commit the loop didn't make was added to the PR. The next attempt takes it in and starts again from checks."
	for _, c := range []struct {
		recorded, english string
		backToImplement   bool
	}{
		{wrap.ConflictRefusal + "保存", "Merging main hit a conflict: 保存", true},
		{wrap.CIRefusal + "build", "CI failed: build", true},
		{wrap.PrePublishRefusal + "lint", "The checks before the PR failed: lint", true},
		{"CI が終わらない: 30 分待っても終わらない検査がある", "CI didn't finish: 30 分待っても終わらない検査がある", false},
		{moved, movedEnglish, false},
		{wrap.CIRefusal + "build\n[build]\nCI が終わらない: 例", "CI failed: build\n[build]\nCI が終わらない: 例", true},
	} {
		r := newRecord(t, 1)
		r.intake("r1", "甲")
		r.run("r1/甲", domain.StepDesign, 1, domain.GatePass, designResult(result.SlicePlan{ID: "s1", Title: "一", Files: []string{"a"}}))
		r.run("r1/甲", domain.StepPublish, 1, domain.GateBack, result.Step{Publish: &result.Publish{Refused: c.recorded}})
		r.run("r1/甲", domain.StepImplement, 1, domain.GatePass, result.Step{Implement: &result.Implement{Files: []string{"a"}}})
		for language, want := range map[message.Language]string{message.Japanese: c.recorded, message.English: c.english} {
			d, ok := boardview.Detail(boardview.Snapshot{Entries: r.entries, Held: true, Language: language}, r.at, "r1/甲", nil)
			if !ok {
				t.Fatal("テーマの中身が無い")
			}
			published, fixed := refusedItems(d.Handoffs)
			if !slices.Equal(published, strings.Split(want, "\n")) {
				t.Errorf("%s 公開の行: %q（%q のはず）", language, published, want)
			}
			if (c.backToImplement || len(fixed) > 0) && !slices.Equal(fixed, strings.Split(want, "\n")) {
				t.Errorf("%s 戻った直しの行: %q（%q のはず）", language, fixed, want)
			}
		}
	}
}
