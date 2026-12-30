//go:build unix

//declscope:namespace real

package scenario

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/scenario/script"
)

var realJapanese = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}、。「」（）・]`)

func TestScenarioRealEnglishLoopNotifiesTheAttemptLimitWithoutJapanese(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	command, sent := filepath.Join(dir, "notify"), filepath.Join(dir, "sent")
	if err := os.WriteFile(command, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" \"$LOOP_TURN_TEXT\" >> '"+sent+"'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	w := realWorld(t, "  question-notify:", "    command: "+command+" {title} {message}", "language: en")
	w.env = append(w.env, "LC_ALL=ja_JP.UTF-8")
	w.rule(string(domain.StepDesign), script.DoRefuse)
	runner := w.startRunner(false)
	w.until("試行の上限が知らされる", realLimit, func() bool {
		raw, err := os.ReadFile(sent)
		return err == nil && strings.Contains(string(raw), string(domain.LimitReached)) && w.laneState(flowThemeLane) == "escalated"
	})
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d\n%s", code, w.tail())
	}
	raw, err := os.ReadFile(sent)
	if err != nil {
		t.Fatal(err)
	}
	said := map[string]string{"通知": string(raw)}
	for _, e := range w.entries() {
		said["記録の理由"] += e.Note() + "\n"
	}
	for name, text := range said {
		if realJapanese.MatchString(text) || !strings.Contains(text, "The reply has no loop-result block") {
			t.Errorf("%s が、返答の合わない所の英語の文でない:\n%s", name, text)
		}
	}
}

func TestScenarioRealEnglishLoopReachesThePullWithoutJapanese(t *testing.T) {
	t.Parallel()
	w := realWorld(t, "language: en")
	// WHY: 機械の言語を日本語にしないと、ループの言語でなく機械の言語で出ても通る
	w.env = append(w.env, "LC_ALL=ja_JP.UTF-8")
	sys, ok := w.sys.(realSystem)
	if !ok {
		t.Fatal("本物の loopctl の系でない")
	}
	said := map[string]string{}
	ask := func(name string, args ...string) {
		out, err := sys.command(w, append([]string{name, "--config", sys.config}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("loopctl %s: %v\n%s", name, err, out)
		}
		said["loopctl "+name] = string(out)
	}
	ask("request", "A failed read does not say why")
	runner := w.startRunner(false)
	w.until("PR が出て周が閉じる", realLimit, func() bool { return len(w.pullRequests()) == 1 && flowFinished(w)() })
	ask("status")
	ask("metrics")
	if code := w.haltRunner(runner); code != 0 {
		t.Fatalf("止めたランナーの終了コード %d\n%s", code, w.tail())
	}

	pull := w.pullRequests()[0]
	if problems := wrap.EnglishPullBodyProblems(pull.Body, 0, []string{"request-1"}, func(string) bool { return false }); len(problems) != 0 {
		t.Errorf("出した PR の本文: %q\n%s", problems, pull.Body)
	}
	said["PR"] = pull.Title + "\n" + pull.Body
	said["コミットの文"] = w.git(w.origin, "log", "--format=%s", "main.."+pull.Head)
	for name, path := range map[string]string{"ランナーの出力": filepath.Join(w.root, "runner.out"),
		"ランナーのログ": filepath.Join(w.loop, "harness", "go-runner", "runner.log")} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		said[name] = string(raw)
	}
	for _, e := range w.entries() {
		said["記録の理由"] += e.Note() + "\n"
	}
	for name, text := range said {
		if realJapanese.MatchString(text) || strings.TrimSpace(text) == "" && name != "記録の理由" {
			t.Errorf("%s に日本語が残るか、空:\n%s", name, text)
		}
	}
	if retro := w.briefs(domain.StepRetro); len(retro) == 0 || !strings.Contains(retro[0], "## Figures for round 1") {
		t.Errorf("振り返りの依頼文に英語の数字の表が無い（%d 件）", len(retro))
	}
	for _, step := range []domain.StepID{domain.StepIntake, domain.StepDesign, domain.StepAccept, domain.StepRetro} {
		if briefs := w.briefs(step); len(briefs) == 0 || !strings.Contains(briefs[0], "英語で書く。") {
			t.Errorf("%s の依頼文が英語で書くよう求めていない（%d 件）", step, len(briefs))
		}
	}
}
