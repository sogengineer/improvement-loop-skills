//declscope:core

package wrap

import (
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: 直す前の中身でも組めるよう、前からある名前だけを使う
func formalLeft(t *testing.T, f *fakeFormal, entries []domain.Entry, check *result.FormalCheck) []result.Question {
	t.Helper()
	r, _ := formalRig(f, entries, check)
	got := mustRun(t, r, formalOrder())
	if got.Reason != domain.ReplyRecorded {
		t.Fatalf("%s %v", got.Reason, got.Refusal)
	}
	return got.Result.Questions
}

func formalAsksAbout(questions []result.Question, order string) bool {
	return len(questions) == 1 && questions[0].ID == FormalQuestion && questions[0].Premise == order &&
		len(questions[0].Choices) > 1 && questions[0].Choices[0].ID == FormalProceed
}

func TestACounterexampleToFixIsAskedAgainWhenTheCheckCannotRun(t *testing.T) {
	const order = "取る前に切れる"
	entries := append(make([]domain.Entry, 0, 4), formalAsked(t, order), formalAnswered(FormalQuestion, "fix"))
	if got := formalLeft(t, &fakeFormal{skip: SkipNoDocker}, entries, nil); !formalAsksAbout(got, order) {
		t.Fatalf("直すと決めた反例が、問いも無く実装へ進む: %+v", got)
	}
	entries = append(entries, formalAsked(t, order), formalAnswered(FormalQuestion, FormalProceed))
	if got := formalLeft(t, &fakeFormal{skip: SkipNoDocker}, entries, nil); len(got) != 0 {
		t.Fatalf("残すと答えた後も問う: %+v", got)
	}
	if got := formalLeft(t, &fakeFormal{skip: SkipNoDocker}, nil, nil); len(got) != 0 {
		t.Fatalf("反例が無いのに問う: %+v", got)
	}
}

func TestAFixThatWasNotRecheckedBeforeTheLimitIsAsked(t *testing.T) {
	check := &result.FormalCheck{Verdict: "checked", Counterexamples: []result.Counterexample{{Order: "取る前に切れる", State: "fixed"}}}
	if got := formalLeft(t, &fakeFormal{expired: true}, nil, check); !formalAsksAbout(got, "取る前に切れる") {
		t.Fatalf("調べ直していない直しが、問いも無く実装へ進む: %+v", got)
	}
}

func TestAnAskedRecheckOpensTheCheckAgainAfterAnExpiredAttempt(t *testing.T) {
	f := &fakeFormal{finished: true, passed: true}
	entries := []domain.Entry{formalEnded(1, domain.LeaseExpired), formalAsked(t, "取る前に切れる"), formalAnswered(FormalQuestion, "recheck")}
	check := &result.FormalCheck{Verdict: "checked", Counterexamples: []result.Counterexample{{Order: "取る前に切れる", State: "fixed"}}}
	if got := formalLeft(t, f, entries, check); len(got) != 0 || len(f.names) != 1 {
		t.Fatalf("調べ直すと答えても調べない: %+v %v", got, f.names)
	}
}

func TestASkippedDesignKeepsTheTestOfACounterexample(t *testing.T) {
	asked, err := domain.NewJudgedEntry(domain.NewStamp(1, 1, "r1/t", 1), domain.NewRun(domain.StepDesign, domain.NewTarget("t", ""), 1), domain.GateAsk, false,
		`{"design":{"formal_check":{"verdict":"checked","counterexamples":[{"order":"取る前に切れる","state":"open","criterion":"c1","test":"lock/a_test.go"}]}},`+
			`"questions":[{"id":"formal-check-left","premise":"取る前に切れる"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := formalRig(&fakeFormal{skip: SkipNoDocker}, []domain.Entry{asked, formalAnswered(FormalQuestion, FormalProceed)}, nil)
	if got := mustRun(t, r, formalOrder()); got.Reason == domain.ReplyRecorded {
		t.Fatal("反例の試験の条件が設計に無いのに通る")
	}
}

func TestAFixIsNotCoveredByAnotherCounterexampleThatIsLeft(t *testing.T) {
	entries := []domain.Entry{formalAsked(t, "取る前に切れる"), formalAnswered(FormalQuestion, FormalProceed)}
	check := &result.FormalCheck{Verdict: "checked", Counterexamples: []result.Counterexample{
		{Order: "取る前に切れる", State: "accepted"}, {Order: "再開が重なる", State: "fixed"}}}
	for passed, ok := range map[bool]bool{false: false, true: true} {
		r, _ := formalRig(&fakeFormal{finished: true, passed: passed}, entries, check)
		if got := mustRun(t, r, formalOrder()); (got.Reason == domain.ReplyRecorded) != ok {
			t.Fatalf("通った出力 %v: %s %v", passed, got.Reason, got.Refusal)
		}
	}
}
