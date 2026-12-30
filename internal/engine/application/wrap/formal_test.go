//declscope:core

package wrap

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type formalSeen struct {
	check *result.FormalCheck
	brief string
	by    string
}

// WHY: 3通りの返答の形のどれで確かめたかと、依頼文へ渡した作業フォルダを見る
func formalRig(f *fakeFormal, entries []domain.Entry, check *result.FormalCheck) (*rig, *formalSeen) {
	seen := &formalSeen{}
	r := newRig(entries, nil, nil)
	answer := func(by string) func(domain.StepID, string) (*result.Step, []string) {
		return func(domain.StepID, string) (*result.Step, []string) {
			seen.by = by
			if check != nil {
				copied := *check
				seen.check = &copied
			}
			return &result.Step{Design: &result.Design{FormalCheck: seen.check}}, nil
		}
	}
	r.deps.Formal, r.deps.CheckReply = f, answer("plain")
	r.deps.CheckFormal, r.deps.CheckSkipped = answer("asked"), answer("dropped")
	r.deps.RenderBrief = func(_ domain.StepID, in BriefInputs) (string, error) {
		seen.brief = in.FormalDir
		return "依頼文", nil
	}
	return r, seen
}

const formalHour = domain.Instant(60 * domain.Minute)

func formalOrder() shape.Order {
	o := orderFor(domain.StepDesign)
	o.LeaseUntil = formalHour
	return o
}

func formalEnded(token int64, reason domain.Reason) domain.Entry {
	return domain.NewReapedEntry(domain.NewStamp(1, 1, "r1/t", token), domain.NewRun(domain.StepDesign, domain.NewTarget("t", ""), 1), reason, false)
}

func formalAnswered(question, choice string) domain.Entry {
	return domain.NewAnsweredEntry(domain.NewStamp(1, 1, "r1/t", 1), `{"question":"`+question+`","choice":"`+choice+`"}`)
}

func formalAsked(t *testing.T, order string) domain.Entry {
	t.Helper()
	e, err := domain.NewJudgedEntry(domain.NewStamp(1, 1, "r1/t", 1), domain.NewRun(domain.StepDesign, domain.NewTarget("t", ""), 1), domain.GateAsk, false,
		`{"questions":[{"id":"formal-check-left","premise":"`+order+`"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func formalJudged(t *testing.T, token int64, decision domain.GateDecision) domain.Entry {
	t.Helper()
	e, err := domain.NewJudgedEntry(domain.NewStamp(1, 1, "r1/t", token), domain.NewRun(domain.StepDesign, domain.NewTarget("t", ""), 1), decision, false, "{}")
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestAnUnusableFormalCheckLetsTheDesignPassWithItsReason(t *testing.T) {
	cases := map[string]struct {
		open    string
		entries []domain.Entry
		lease   domain.Instant
		skip    string
		asked   int
	}{
		"プラグインが無い":   {open: SkipNoPlugin, lease: formalHour, skip: SkipNoPlugin, asked: 1},
		"Docker が無い": {open: SkipNoDocker, lease: formalHour, skip: SkipNoDocker, asked: 1},
		"ぶつかった":      {open: SkipCollision, lease: formalHour, skip: SkipCollision, asked: 1},
		"前の試行が断られた":  {entries: []domain.Entry{formalEnded(1, domain.LeaseExpired), formalEnded(2, domain.PermissionDenied), formalEnded(3, domain.NoReply)}, lease: formalHour, skip: SkipDenied},
		"前の試行が切れた":   {entries: []domain.Entry{formalEnded(1, domain.LeaseExpired)}, lease: formalHour, skip: SkipTimeLimit},
		"リースが残っていない": {lease: domain.Instant(formalMargin), skip: SkipTimeLimit},
	}
	for name, c := range cases {
		f := &fakeFormal{skip: c.open}
		r, seen := formalRig(f, c.entries, nil)
		o := formalOrder()
		o.LeaseUntil = c.lease
		got := mustRun(t, r, o)
		if got.Reason != domain.ReplyRecorded || seen.by != "dropped" || seen.brief != "" || len(f.names) != c.asked {
			t.Fatalf("%s: %+v %+v %v", name, got, seen, f.names)
		}
		if check := got.Result.Design.FormalCheck; check.Verdict != "skipped" || check.Skip != c.skip || check.Reason == "" {
			t.Fatalf("%s: %+v", name, check)
		}
	}
}

func TestAPassedOrReturnedDesignStartsAFreshTurn(t *testing.T) {
	entries := []domain.Entry{formalEnded(1, domain.PermissionDenied), formalJudged(t, 2, domain.GateBack), formalEnded(3, domain.NoReply)}
	f := &fakeFormal{finished: true, passed: true}
	r, seen := formalRig(f, entries, &result.FormalCheck{Verdict: "checked"})
	got := mustRun(t, r, formalOrder())
	if got.Reason != domain.ReplyRecorded || seen.by != "asked" || !strings.HasSuffix(f.names[0], "-2") || seen.brief != "/formal/"+f.names[0] {
		t.Fatalf("%+v %+v %v", got, seen, f.names)
	}
	if f.until != formalHour.Add(-formalMargin) || f.stopped != 1 {
		t.Fatalf("期限 %d・片付け %d 回", f.until, f.stopped)
	}
}

func TestTheFormalCheckDoesNotPassOnTheReplyAlone(t *testing.T) {
	of := func(verdict, state string) result.FormalCheck {
		c := result.FormalCheck{Verdict: verdict}
		if state != "" {
			c.Counterexamples = []result.Counterexample{{Order: "取る前に切れる", State: state}}
		}
		return c
	}
	asked := formalAsked(t, "取る前に切れる")
	proceed := formalAnswered("formal-check-left", "proceed")
	cases := map[string]struct {
		finished, passed bool
		entries          []domain.Entry
		check            result.FormalCheck
		ok               bool
	}{
		"出力が無い":         {check: of("checked", "")},
		"通った出力が無い":      {finished: true, check: of("checked", "fixed")},
		"通った出力がある":      {finished: true, passed: true, check: of("checked", "fixed"), ok: true},
		"答えが無いのに残す":     {finished: true, check: of("checked", "accepted")},
		"別の問いへの答え":      {finished: true, entries: []domain.Entry{asked, formalAnswered("other", "proceed")}, check: of("checked", "accepted")},
		"前の回の答え":        {finished: true, entries: []domain.Entry{asked, proceed, formalJudged(t, 2, domain.GatePass)}, check: of("checked", "accepted")},
		"残すと答えた":        {finished: true, entries: []domain.Entry{asked, proceed}, check: of("checked", "accepted"), ok: true},
		"飛ばしたのに答え無しで残す": {check: of("skipped", "accepted")},
		"要らない":          {check: of("not_needed", ""), ok: true},
	}
	for name, c := range cases {
		r, _ := formalRig(&fakeFormal{finished: c.finished, passed: c.passed}, c.entries, &c.check)
		got := mustRun(t, r, formalOrder())
		if (got.Reason == domain.ReplyRecorded) != c.ok || c.ok == (len(got.Refusal) > 0) {
			t.Fatalf("%s: %s %v", name, got.Reason, got.Refusal)
		}
	}
}

func TestAnAnswerCoversOnlyTheCounterexampleThatWasAsked(t *testing.T) {
	a, b := formalAsked(t, "取る前に切れる"), formalAsked(t, "再開が重なる")
	proceed, fix := formalAnswered("formal-check-left", "proceed"), formalAnswered("formal-check-left", "fix")
	for name, c := range map[string]struct {
		entries []domain.Entry
		ok      bool
	}{
		"直すと答えた反例": {entries: []domain.Entry{a, proceed, b, fix}},
		"問うていない反例": {entries: []domain.Entry{a, proceed}},
		"両方残すと答えた": {entries: []domain.Entry{a, proceed, b, proceed}, ok: true},
	} {
		check := result.FormalCheck{Verdict: "checked", Counterexamples: []result.Counterexample{
			{Order: "取る前に切れる", State: "accepted"}, {Order: "再開が重なる", State: "accepted"}}}
		r, _ := formalRig(&fakeFormal{finished: true}, c.entries, &check)
		got := mustRun(t, r, formalOrder())
		if (got.Reason == domain.ReplyRecorded) != c.ok {
			t.Fatalf("%s: %s %v", name, got.Reason, got.Refusal)
		}
	}
}

func TestACheckStoppedByTheLimitIsRecordedAsSkipped(t *testing.T) {
	r, _ := formalRig(&fakeFormal{expired: true}, nil, &result.FormalCheck{Verdict: "checked", Counterexamples: []result.Counterexample{{State: "fixed"}}})
	got := mustRun(t, r, formalOrder())
	check := got.Result.Design.FormalCheck
	if got.Reason != domain.ReplyRecorded || check.Verdict != "skipped" || check.Skip != SkipTimeLimit || len(check.Counterexamples) != 1 {
		t.Fatalf("%+v %+v", got, check)
	}
}

func TestOtherStepsAndLoopsWithoutTheSettingDoNotOpenAFormalCheck(t *testing.T) {
	f := &fakeFormal{}
	r, seen := formalRig(f, nil, nil)
	mustRun(t, r, orderFor(domain.StepReview))
	if len(f.names) != 0 || seen.by != "plain" {
		t.Fatalf("%v %+v", f.names, seen)
	}
	r, seen = formalRig(f, nil, nil)
	r.deps.Formal = nil
	got := mustRun(t, r, formalOrder())
	if len(f.names) != 0 || seen.by != "plain" || got.Result.Design.FormalCheck != nil {
		t.Fatalf("%v %+v", f.names, seen)
	}
}

func TestAnAskedCounterexampleCannotBeDroppedFromTheNextReply(t *testing.T) {
	entries := []domain.Entry{formalAsked(t, "取る前に切れる"), formalAnswered("formal-check-left", "fix")}
	for name, check := range map[string]result.FormalCheck{
		"要らないと言い直す":  {Verdict: "not_needed"},
		"反例を省いて調べた":  {Verdict: "checked"},
		"反例を省いて飛ばした": {Verdict: "skipped"},
	} {
		r, _ := formalRig(&fakeFormal{finished: true, passed: true}, entries, &check)
		if got := mustRun(t, r, formalOrder()); got.Reason == domain.ReplyRecorded {
			t.Fatalf("%s: 直すと答えた反例が消えて通った", name)
		}
	}
	r, _ := formalRig(&fakeFormal{skip: SkipNoDocker}, entries, nil)
	got := mustRun(t, r, formalOrder())
	if left := got.Result.Design.FormalCheck.Counterexamples; len(left) != 1 || left[0].State != "open" {
		t.Fatalf("飛ばした記録に問うた反例が無い: %+v", left)
	}
}

func TestACounterexampleThatWasNotAskedCannotDisappear(t *testing.T) {
	asked, err := domain.NewJudgedEntry(domain.NewStamp(1, 1, "r1/t", 1), domain.NewRun(domain.StepDesign, domain.NewTarget("t", ""), 1), domain.GateAsk, false,
		`{"design":{"formal_check":{"verdict":"checked","counterexamples":[{"order":"取る前に切れる","state":"open"},{"order":"再開が重なる","state":"open"}]}},`+
			`"questions":[{"id":"formal-check-left","premise":"取る前に切れる"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	entries := []domain.Entry{asked, formalAnswered("formal-check-left", "proceed")}
	check := result.FormalCheck{Verdict: "checked", Counterexamples: []result.Counterexample{{Order: "取る前に切れる", State: "accepted"}}}
	r, _ := formalRig(&fakeFormal{finished: true}, entries, &check)
	if got := mustRun(t, r, formalOrder()); got.Reason == domain.ReplyRecorded {
		t.Fatal("問うていない反例が消えて通った")
	}
}

func TestAnAnswerDoesNotCoverAnotherCounterexampleNamedInThePremise(t *testing.T) {
	entries := []domain.Entry{formalAsked(t, "再開が重なる場合は直しましたが、取る前に切れる場合が残ります"), formalAnswered("formal-check-left", "proceed")}
	check := result.FormalCheck{Verdict: "checked", Counterexamples: []result.Counterexample{
		{Order: "再開が重なる", State: "accepted"}, {Order: "取る前に切れる", State: "accepted"}}}
	r, _ := formalRig(&fakeFormal{finished: true}, entries, &check)
	if got := mustRun(t, r, formalOrder()); got.Reason == domain.ReplyRecorded {
		t.Fatal("前提の一部に書いた反例まで、残すと答えたことになる")
	}
}

// WHY: 反例が返答に載る前に切れた回は、記録に反例が無く出力だけが残る
func TestACounterexampleLeftOnlyInTheOutputIsAsked(t *testing.T) {
	const found = "Invariant Safe is violated 30 distinct states"
	for name, c := range map[string]struct {
		open    string
		expired bool
		entries []domain.Entry
		check   *result.FormalCheck
	}{
		"前の試行が切れた":       {entries: []domain.Entry{formalEnded(1, domain.LeaseExpired)}},
		"Docker が無い":     {open: SkipNoDocker},
		"エージェントが飛ばしたと返す": {check: &result.FormalCheck{Verdict: "skipped"}},
		"上限で止まった":        {expired: true, check: &result.FormalCheck{Verdict: "checked"}},
	} {
		f := &fakeFormal{skip: c.open, left: found, expired: c.expired, finished: true, passed: true}
		questions := formalLeft(t, f, c.entries, c.check)
		if len(questions) != 1 || !formalAsksAbout(questions, questions[0].Premise) || !strings.Contains(questions[0].Premise, found) {
			t.Fatalf("%s: 出力の反例が、問いも無く実装へ進む: %+v", name, questions)
		}
		entries := append(c.entries, formalAsked(t, questions[0].Premise), formalAnswered(FormalQuestion, FormalProceed))
		if c.check != nil {
			c.check.Counterexamples = []result.Counterexample{{Order: questions[0].Premise, State: "accepted"}}
		}
		if again := formalLeft(t, f, entries, c.check); len(again) != 0 {
			t.Fatalf("%s: 残すと答えた後も問う: %+v", name, again)
		}
	}
	r, _ := formalRig(&fakeFormal{left: found}, nil, &result.FormalCheck{Verdict: "not_needed"})
	if got := mustRun(t, r, formalOrder()); got.Reason == domain.ReplyRecorded {
		t.Fatal("反例の出力があるのに、要らないで通る")
	}
}
