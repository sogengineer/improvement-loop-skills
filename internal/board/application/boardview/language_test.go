//declscope:core

package boardview_test

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

var japaneseLetters = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}、。「」（）・]+`)

func englishRecord(t *testing.T) *record {
	t.Helper()
	r := newRecord(t, 1)
	r.run("r1", domain.StepIntake, 1, domain.GatePass, result.Step{Intake: &result.Intake{Requests: []result.Request{
		{ID: "a", Title: "Alpha", Source: "ai", Verdict: "adopt", Theme: "a"},
		{ID: "b", Title: "Beta", Source: "ai", Verdict: "defer"},
	}}})
	r.run("r1/a", domain.StepDesign, 1, domain.GateAsk, result.Step{Questions: []result.Question{{ID: "q", Title: "Which way",
		Choices: []result.Choice{{ID: "x", Label: "Left"}}}}})
	r.add(domain.NewAnsweredEntry(r.stamp("r1/a", 0), `{"question":"q","choice":"x","text":"please"}`))
	r.run("r1/a", domain.StepDesign, 1, domain.GatePass, result.Step{Design: &result.Design{Premises: []result.Premise{{Claim: "premise"}},
		Criteria: []result.Criterion{{ID: "c", Text: "condition", Verify: "test"}}, Slices: []result.SlicePlan{{ID: "s1", Title: "first", Files: []string{"a"}}}}})
	r.run("r1/a/s1", domain.StepImplement, 1, domain.GatePass, result.Step{Implement: &result.Implement{Commits: []string{"h"},
		Files: []string{"a"}, Handoff: result.Handoff{Notes: "note"}}})
	r.run("r1/a", domain.StepCheck, 1, domain.GateBack, result.Step{Check: &result.Check{Tree: "T", Failures: "FAIL one"}})
	r.run("r1/a", domain.StepReview, 1, domain.GateBack, result.Step{Review: &result.Review{Findings: []result.Finding{{ID: "f", Severity: "high", Text: "broken"}}}})
	r.run("r1/a", domain.StepAccept, 1, domain.GateBack, result.Step{Accept: &result.Accept{Criteria: []result.CriterionVerdict{{ID: "gone", Verdict: "unmet"}}}})
	r.run("r1/a", domain.StepPublish, 1, domain.GateBack, result.Step{Publish: &result.Publish{Refused: "main の取り込みで衝突した: a.go"}})
	return r
}

func spoken(t *testing.T, r *record, l message.Language) string {
	t.Helper()
	s := boardview.Snapshot{Entries: r.entries, SignalAt: r.at, Language: l}
	detail, ok := boardview.Detail(s, r.at, "r1/a", nil)
	raw, err := json.Marshal([]any{boardview.Build(s, r.at), detail})
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	return string(raw)
}

func TestAnEnglishReaderSeesNoJapaneseFromAnEnglishRecord(t *testing.T) {
	r := englishRecord(t)
	for _, cause := range []domain.EscalationCause{"", domain.RunTimeLimit} {
		if cause != "" {
			r.add(domain.NewEscalatedEntry(r.stamp("", 0), cause, "", 0))
		}
		if found := japaneseLetters.FindAllString(spoken(t, r, message.English), -1); found != nil {
			t.Errorf("%q: 英語に日本語が残る %q", cause, found)
		}
		if ja := spoken(t, r, message.Japanese); ja != spoken(t, r, "") || !japaneseLetters.MatchString(ja) {
			t.Errorf("%q: 言語を渡さない読みが日本語と違う", cause)
		}
	}
}

func TestSwitchingTheLanguageChangesStepNamesAndStopReasonsAtOnce(t *testing.T) {
	r := englishRecord(t)
	r.add(domain.NewEscalatedEntry(r.stamp("", 0), domain.RunTimeLimit, "", 0))
	base := boardview.Snapshot{Entries: r.entries, SignalAt: r.at}
	english := base
	english.Language = message.English
	var kept boardview.Reused
	read := func(s boardview.Snapshot) (*boardview.View, string) {
		v := kept.View(s, r.at)
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return v, string(raw)
	}
	first, ja := read(base)
	_, en := read(english)
	again, back := read(base)
	if !strings.Contains(ja, "受け入れ") || !strings.Contains(en, "Acceptance") || japaneseLetters.MatchString(en) {
		t.Errorf("ステップの名と止まった理由が替わらない:\n%s\n%s", ja, en)
	}
	if again != first || back != ja {
		t.Errorf("日本語に戻した読みが違う:\n%s", back)
	}
}
