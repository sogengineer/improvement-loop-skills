//declscope:namespace templates

package templates

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestOnlyTheDesignBriefWithAWorkFolderAsksForTheFormalCheck(t *testing.T) {
	const heading = "## 形式検証"
	render := func(id domain.StepID, dir string) string {
		got, err := engine.NewBriefs(New(), "").Render(id, wrap.BriefInputs{Order: shape.Order{Loop: "/loop", Round: 1, Theme: "t", Lane: "r1/t", Step: id, Attempt: 1}, FormalDir: dir})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	got := render(domain.StepDesign, "/tmp/formal/r1-t")
	for _, want := range []string{
		heading, `"formal_check": {`, "`proofsniff:proofsniff` の手順0の表", "表はここに写さない",
		"スキルの続きを呼ばず", "順番の問題は TLA+", "手順1〜4と6だけ", "手順7と8は使わない", "`/tmp/formal/r1-t`",
		"`formal-check-left`", "`proceed`", "試験を受け入れの条件に足し",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("設計の依頼文に %q が無い:\n%s", want, got)
		}
	}
	off := render(domain.StepDesign, "")
	if strings.Contains(off, "形式検証") || strings.Contains(off, "formal_check") {
		t.Errorf("作業フォルダの無い設計の依頼文に形式検証がある:\n%s", off)
	}
	_, today, found := strings.Cut(off, "## 人に問うこと")
	if !found || !strings.HasSuffix(today, "決めずに問う。\n") || !strings.Contains(got, strings.TrimSuffix(today, "\n")+"\n\n"+heading) {
		t.Errorf("形式検証の節が、今の節の後ろに足されていないか、今の節を変えた:\n%s", got)
	}
	implement := render(domain.StepImplement, "/tmp/formal/r1-t")
	for _, never := range []string{heading, "proofsniff", "formal_check"} {
		if strings.Contains(implement, never) {
			t.Errorf("実装の依頼文に %q がある", never)
		}
	}
}
