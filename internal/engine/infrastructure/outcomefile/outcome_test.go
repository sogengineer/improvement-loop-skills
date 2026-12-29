//declscope:core

package outcomefile

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/stepfile"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: 偽の読み手では、実際の読み取りの誤りに日本語が残るのを検出できない
func TestAResultThatCannotBeReadIsExplainedInTheLanguageOfTheLoop(t *testing.T) {
	broken := filepath.Join(t.TempDir(), "broken.json")
	old := filepath.Join(t.TempDir(), "old.json")
	for path, text := range map[string]string{broken: "{", old: `{"format":-1}`} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	japanese := regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}]`)
	issued := domain.NewIssuedEntry(domain.NewStamp(1, 1, "r1", 1), domain.NewRun(domain.StepIntake, domain.NewTarget("", ""), 1), 100)
	for _, path := range []string{filepath.Join(t.TempDir(), "none.json"), broken, old} {
		for _, l := range []message.Language{message.Japanese, message.English} {
			e := engine.NewEngine(engine.Options{Language: l}, NewReader(), nil, nil, func() domain.Instant { return 2 })
			_, err := e.Record(context.Background(), []domain.Entry{issued}, "r1", 1, path)
			if !errors.Is(err, engine.ErrNoOutcome) || japanese.MatchString(err.Error()) != (l == message.Japanese) {
				t.Errorf("%s の誤り: %v", l, err)
			}
		}
	}
}

func TestOutcomeIsWrittenOnceAndReadsBackAsTheContractSays(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out.json")
	o := shape.Outcome{Lane: "r1/t", Token: 9, Step: domain.StepCheck, Reason: domain.ReplyRecorded, Model: "m",
		Usage:  domain.NewMissingUsage("engine_step"),
		Checks: []shape.CheckResult{{Check: "G1", Tree: "abc", Passed: true, Took: 12, Reused: true}},
		Result: &result.Step{Check: &result.Check{Tree: "abc", Passed: true}}}
	if err := NewWriter().Write(path, o); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := stepfile.DecodeOutcome(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.Lane != "r1/t" || got.Token != 9 || got.Step != "check" || got.UsageMissing != "engine_step" || got.Usage != nil ||
		got.Checks[0].TookMS != 12 || !got.Checks[0].Reused || got.StepResult.Check.Tree != "abc" {
		t.Fatalf("結果 %+v", got)
	}
	left, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 1 {
		t.Fatalf("一時のファイルが残った %v", left)
	}
}

func TestUsageIsWrittenWhenKnown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.json")
	if err := NewWriter().Write(path, shape.Outcome{Step: domain.StepReview, Reason: domain.ReplyRecorded, Usage: domain.NewUsage(1, 2, 3)}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := stepfile.DecodeOutcome(raw)
	if err != nil || got.Usage == nil || got.Usage.Cache != 3 || got.UsageMissing != "" {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestARefusedReplyIsReadBackWhole(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.json")
	reply := "```loop-result\n{\"review\":{}}\n```\n<b>&"
	if err := NewWriter().Write(path, shape.Outcome{Step: domain.StepReview, Reason: domain.ReplyRefused, Refusal: []string{"形が違う"}, Reply: reply, Usage: domain.NewUsage(1, 2, 3)}); err != nil {
		t.Fatal(err)
	}
	if got, _, err := NewReader().Read(path); err != nil || got.Reply != reply || len(got.Refusal) != 1 {
		t.Fatalf("返答が変わった: %+v %v", got, err)
	}
}

func TestWriteFailsWhenTheFolderIsMissing(t *testing.T) {
	err := NewWriter().Write(filepath.Join(t.TempDir(), "no", "out.json"), shape.Outcome{})
	if err == nil {
		t.Fatal("置き場が無いのに成功した")
	}
	if got := message.FromError(err).In(message.English); regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}]`).MatchString(got) {
		t.Errorf("英語の誤りに日本語が残る: %s", got)
	}
}
