//declscope:core

package enginecli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
)

func TestAnAnswerMustNameAnAskedQuestionAndOneOfItsChoices(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		dir, config, loop := answerRulesConfig(rt)
		defer func() {
			_ = os.RemoveAll(dir) // WHY: 試験の後片付け。消せなくても次の試験は別のフォルダを使う
		}()
		if code, _, errOut := call(t, start, "--config", config); code != exitOK {
			rt.Fatal(errOut)
		}
		var asked result.Step
		ids := []string{"q1", "q2"}[:rapid.IntRange(1, 2).Draw(rt, "questions")]
		for _, id := range ids {
			asked.Questions = append(asked.Questions, result.Question{ID: id, Choices: []result.Choice{{ID: "yes"}, {ID: "no"}}, Recommended: "yes"})
		}
		raw, err := json.Marshal(asked)
		if err != nil {
			rt.Fatal(err)
		}
		store := recordfile.NewRecordFile(settings.Record(loop), func() domain.Instant { return 5 }, nil)
		stamp := domain.NewStamp(10, 1, "r1", 1)
		run := domain.NewRun(domain.StepIntake, domain.NewTarget("", ""), 1)
		end, err := domain.NewJudgedEntry(stamp, run, domain.GateAsk, false, string(raw))
		if err != nil {
			rt.Fatal(err)
		}
		for _, e := range []domain.Entry{domain.NewIssuedEntry(stamp, run, 100), end.WithUsage(domain.NewMissingUsage("x"))} {
			if _, err := store.Append(e); err != nil {
				rt.Fatal(err)
			}
		}
		question := rapid.SampledFrom([]string{"q1", "q2", "q9"}).Draw(rt, "question")
		choice := rapid.SampledFrom([]string{"yes", "no", "maybe"}).Draw(rt, "choice")
		fits := (question == "q1" || (question == "q2" && len(ids) == 2)) && choice != "maybe"
		code, _, errOut := call(t, answer, "--config", config, "--lane", "r1", "--question", question, "--choice", choice)
		rec, err := store.Load()
		if err != nil {
			rt.Fatal(err)
		}
		switch state := rec.Lane("r1").State(); {
		case fits && (code != exitOK || state != domain.Pending):
			rt.Fatalf("問いにある答え %s/%s を受けない: %d %s %s", question, choice, code, state, errOut)
		case !fits && (code == exitOK || state != domain.AwaitingAnswer):
			rt.Fatalf("問いに無い答え %s/%s を受けた（問い %v）: %d %s", question, choice, ids, code, state)
		}
	})
}

func answerRulesConfig(rt *rapid.T) (string, string, string) {
	dir, err := os.MkdirTemp("", "answer-rules")
	if err != nil {
		rt.Fatal(err)
	}
	reports := filepath.Join(dir, "reports")
	body := fmt.Sprintf("reports-dir: %s\nproject-dir: %s\nworktrees-dir: %s\nrounds: 1\nthemes-per-round: 1\n", reports, filepath.Join(dir, "proj"), filepath.Join(dir, "wt"))
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		rt.Fatal(err)
	}
	return dir, path, filepath.Join(reports, "harness")
}
