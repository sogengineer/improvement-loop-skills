//go:build unix

//declscope:namespace real

package scenario

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const realFormalClaude = `#!/bin/sh
[ "$1" != plugin ] || printf 'claude %s\n' "$*" >> '@CALLS@'
exec '@FAKE@' "$@"
`

const realFormalDocker = `#!/bin/sh
printf 'docker %s\n' "$*" >> '@CALLS@'
exit 0
`

const realFormalSection = "## 形式検証（設計の段階）\n\n形式検証は飛ばしました。理由: proofsniff が使えません。順番の穴は、機械では調べていません。"

func TestScenarioRealFormalCheckIsSkippedWithoutProofsniff(t *testing.T) {
	t.Parallel()
	w := realWorld(t, "  formal-check: auto")
	calls, fake := filepath.Join(w.root, "calls"), filepath.Join(w.root, "real", "claude")
	// WHY: 偽のエージェントは呼ばれた名で振る舞いを決めるので、控える包みの先も claude の名にする
	if err := os.MkdirAll(filepath.Dir(fake), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(mainFakes["fakeagent"], fake); err != nil {
		t.Fatal(err)
	}
	realInitFake(w, "claude", strings.NewReplacer("@CALLS@", calls, "@FAKE@", fake).Replace(realFormalClaude))
	// WHY: 偽物を置かないと、呼ばれた docker が実行者の本物で、呼んだことも分からない
	realInitFake(w, "docker", strings.ReplaceAll(realFormalDocker, "@CALLS@", calls))
	// WHY: 共有の一時フォルダのままだと、実行者の本物のループの作業フォルダまで片付けの対象になる
	w.env = append(w.env, "TMPDIR="+t.TempDir())
	sys, ok := w.sys.(realSystem)
	if !ok {
		t.Fatal("本物の loopctl の系でない")
	}
	sys.run(w, "request", "--config", sys.config, realInitTrouble)
	runner := w.startRunner(false)
	w.until("PR が出て周が閉じる", realLimit, func() bool { return len(w.pullRequests()) == 1 && flowFinished(w)() })
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d\n%s", code, w.tail())
	}

	if body := w.pullRequests()[0].Body; !strings.Contains(body, realFormalSection) {
		t.Errorf("PR の本文に飛ばした理由が無い:\n%s", body)
	}
	design := w.passed(flowThemeLane, domain.StepDesign)
	if design == nil || design.Design == nil || design.Design.FormalCheck == nil ||
		design.Design.FormalCheck.Verdict != "skipped" || design.Design.FormalCheck.Skip != "no_plugin" {
		t.Errorf("設計の結果に飛ばした理由が残っていない: %+v", design)
	}
	if n := w.count(domain.RunEnded, func(e domain.Entry) bool {
		return e.Run().Step() == domain.StepDesign && e.Decision() != domain.GatePass
	}); n != 0 {
		t.Errorf("設計が %d 回通らなかった（問いか差し戻し）", n)
	}
	if briefs := w.briefs(domain.StepDesign); len(briefs) == 0 || strings.Contains(briefs[0], "proofsniff") {
		t.Errorf("使えないのに、設計の依頼文が形式検証を頼んだ（%d 件）", len(briefs))
	}
	raw, err := os.ReadFile(calls)
	if err != nil {
		t.Fatalf("控えが無く、包みを通っていない: %v", err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if strings.HasPrefix(line, "docker ") || strings.Contains(line, "proofsniff") {
			t.Errorf("入れるか起こすコマンドを呼んだ: %q", line)
		}
	}
}
