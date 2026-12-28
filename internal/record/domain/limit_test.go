//declscope:namespace totals

package domain_test

import (
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

var totalsAt = domain.Instant(1797552000000)

func totalsApply(t *testing.T, rec domain.Record, entries ...domain.Entry) domain.Record {
	t.Helper()
	for _, e := range entries {
		next, err := rec.Apply(e)
		if err != nil {
			t.Fatalf("%s を受け付けない: %v", e.Kind(), err)
		}
		rec = next
	}
	return rec
}

func totalsStamp(lane string, at domain.Instant, token int64) domain.Stamp {
	return domain.NewStamp(at, 1, lane, token)
}

var totalsTheme = domain.NewRun(domain.StepDesign, domain.NewTarget("t", ""), 1)

func totalsRun(lane string, token int64, from, to domain.Instant, outcome domain.Outcome, wake domain.Instant, tokens int64) []domain.Entry {
	stamp := totalsStamp(lane, to, token)
	usage := domain.NewUsage(tokens, 0, 0)
	var end domain.Entry
	switch outcome {
	case domain.Progressed:
		end, _ = domain.NewJudgedEntry(stamp, totalsTheme, domain.GatePass, false, "{}") // WHY: 通す は知っている通過判定の値なので誤りを返さない
	case domain.Deferred:
		end = domain.NewDeferredEntry(stamp, totalsTheme, domain.UsageLimit, wake)
	default:
		end = domain.NewReapedEntry(stamp, totalsTheme, domain.NoReply, false)
	}
	return []domain.Entry{
		domain.NewIssuedEntry(totalsStamp(lane, from, token), totalsTheme, from.Add(domain.Hour)),
		end.WithSeat("m", "").WithUsage(usage),
	}
}

func TestTotalsReachRunTimeAndTokens(t *testing.T) {
	rec := totalsApply(t, domain.NewRecord(), totalsRun("a", 1, totalsAt, totalsAt.Add(40*domain.Minute), domain.Progressed, 0, 300)...)
	rec = totalsApply(t, rec, totalsRun("a", 2, totalsAt.Add(domain.Hour), totalsAt.Add(domain.Hour+30*domain.Minute), domain.Progressed, 0, 400)...)
	lane := rec.Lane("a")
	if lane.RanFor() != 70*domain.Minute || lane.Tokens() != 700 {
		t.Fatalf("合計が違う: %d %d", lane.RanFor(), lane.Tokens())
	}
	base := domain.DefaultLimits().WithThemeTries(20)
	cases := []struct {
		name   string
		limits domain.Limits
		want   domain.EscalationCause
	}{
		{"上限の無いとき", base.WithTotals(6*domain.Hour, 0, 0), ""},
		{"実行中の時間", base.WithTotals(6*domain.Hour, 70*domain.Minute, 0), domain.RunTimeLimit},
		{"実行中の時間の手前", base.WithTotals(6*domain.Hour, 71*domain.Minute, 0), ""},
		{"トークン", base.WithTotals(6*domain.Hour, 0, 700), domain.TokenLimit},
		{"トークンの手前", base.WithTotals(6*domain.Hour, 0, 701), ""},
	}
	for _, c := range cases {
		if got, _ := c.limits.Reached(lane, domain.StepDesign); got != c.want {
			t.Errorf("%s: %q（期待 %q）", c.name, got, c.want)
		}
	}
	at := totalsAt.Add(2 * domain.Hour)
	retried := totalsApply(t, rec, domain.NewEscalatedEntry(totalsStamp("a", at, 0), domain.TokenLimit, domain.NoReply, 0),
		domain.NewInstructionEntry(totalsStamp("a", at, 0), domain.Retry)).Lane("a")
	if retried.RanFor() != 0 || retried.Tokens() != 0 || retried.Waited() != 0 || retried.Cause() != "" {
		t.Fatalf("もう一度で合計が0に戻らない: %d %d %d %q", retried.RanFor(), retried.Tokens(), retried.Waited(), retried.Cause())
	}
}

func TestRescheduleTimeIsSummedPerStep(t *testing.T) {
	limits := domain.DefaultLimits().WithTotals(6*domain.Hour, 0, 0)
	rec := totalsApply(t, domain.NewRecord(), totalsRun("a", 1, totalsAt, totalsAt.Add(domain.Minute), domain.Deferred, totalsAt.Add(4*domain.Hour), 0)...)
	rec = totalsApply(t, rec, domain.NewWokeEntry(totalsStamp("a", totalsAt.Add(4*domain.Hour), 0)))
	if limits.RescheduleExceeded(rec.Lane("a")) {
		t.Fatal("4時間で超えた")
	}
	later := totalsAt.Add(4 * domain.Hour)
	rec = totalsApply(t, rec, totalsRun("a", 2, later, later.Add(domain.Minute), domain.Deferred, later.Add(domain.Minute+3*domain.Hour), 0)...)
	if !limits.RescheduleExceeded(rec.Lane("a")) || rec.Lane("a").Rescheduled() != 2 {
		t.Fatalf("合計7時間で超えない: %d", rec.Lane("a").Waited())
	}
	rec = totalsApply(t, rec, domain.NewWokeEntry(totalsStamp("a", later.Add(4*domain.Hour), 0)))
	rec = totalsApply(t, rec, totalsRun("a", 3, later.Add(4*domain.Hour), later.Add(5*domain.Hour), domain.Progressed, 0, 0)...)
	if rec.Lane("a").Waited() != 0 {
		t.Fatal("ステップが進んでも再スケジュールの時間が0に戻らない")
	}
}

func TestRestartBurstStopsIssuingUntilResume(t *testing.T) {
	density := domain.NewDensity(10*domain.Minute, 2)
	rec := totalsApply(t, domain.NewRecord(), domain.NewBootedEntry(totalsAt, false), domain.NewBootedEntry(totalsAt.Add(domain.Minute), false))
	if rec.RestartBurst(totalsAt.Add(domain.Minute), density) {
		t.Fatal("2回で超えた")
	}
	rec = totalsApply(t, rec, domain.NewBootedEntry(totalsAt.Add(2*domain.Minute), false))
	if !rec.RestartBurst(totalsAt.Add(2*domain.Minute), density) || rec.RestartBurst(totalsAt.Add(11*domain.Minute), density) {
		t.Fatal("窓の中の3回で超え、窓を過ぎたら超えないはず")
	}
	if domain.NewDensity(10*domain.Minute, 0).Exceeded(totalsAt, []domain.Instant{totalsAt, totalsAt, totalsAt}) {
		t.Fatal("上限0は数えないはず")
	}
	loop := domain.NewStamp(totalsAt.Add(2*domain.Minute), 0, "", 0)
	rec = totalsApply(t, rec, domain.NewEscalatedEntry(loop, domain.RestartBurst, "", 0))
	if !rec.BootStall() {
		t.Fatal("ランナー自身の起こし直しのエスカレーションに見えない")
	}
	if _, err := rec.Apply(totalsRun("a", 1, totalsAt, totalsAt, domain.Progressed, 0, 0)[0]); err == nil {
		t.Fatal("ループ全体のエスカレーションの間に起こせた")
	}
	if _, err := rec.Apply(domain.NewEscalatedEntry(loop, domain.RestartBurst, domain.NoReply, 0)); err == nil {
		t.Fatal("ループ全体のエスカレーションを2枚出せた")
	}
	rec = totalsApply(t, rec, domain.NewInstructionEntry(loop, domain.Halt), domain.NewBootedEntry(totalsAt.Add(3*domain.Minute), true))
	if rec.Stall() != "" || rec.Halted() || rec.RestartBurst(totalsAt.Add(3*domain.Minute), density) {
		t.Fatal("再開で止めたしるし・ループ全体のエスカレーション・起動の数えが外れない")
	}
}

func TestUnreadableLinesAreCountedWithoutStalling(t *testing.T) {
	loop := domain.NewStamp(totalsAt, 0, "", 0)
	rec := totalsApply(t, domain.NewRecord(), domain.NewEscalatedEntry(loop, domain.UnreadableLines, "", 2),
		domain.NewEscalatedEntry(loop, domain.UnreadableLines, "", 3))
	if rec.UnreadableLines() != 5 || rec.Stall() != "" {
		t.Fatalf("寄せた行の数 %d・ループ全体のエスカレーション %q", rec.UnreadableLines(), rec.Stall())
	}
	totalsApply(t, rec, totalsRun("a", 1, totalsAt, totalsAt, domain.Progressed, 0, 0)...)
}

func TestResumeAfterPreflightClearsDenials(t *testing.T) {
	loop := domain.NewStamp(totalsAt, 0, "", 0)
	denied := domain.NewReapedEntry(totalsStamp("a", totalsAt, 1), totalsTheme, domain.PermissionDenied, false).WithNote("git push").
		WithUsage(domain.NewMissingUsage("x"))
	rec := totalsApply(t, domain.NewRecord(), domain.NewIssuedEntry(totalsStamp("a", totalsAt, 1), totalsTheme, totalsAt.Add(domain.Hour)), denied,
		domain.NewEscalatedEntry(loop, domain.RestartBurst, domain.NoReply, 0), domain.NewBootedEntry(totalsAt, true))
	if len(rec.DeniedOperations()) != 1 {
		t.Fatalf("事前点検でない再開で一覧が消えた: %v", rec.DeniedOperations())
	}
	rec = totalsApply(t, rec, domain.NewEscalatedEntry(loop, domain.PreflightDenied, "", 0).WithNote("断られた"), domain.NewBootedEntry(totalsAt, true))
	if len(rec.DeniedOperations()) != 0 {
		t.Fatalf("事前点検の後の再開で一覧が残った: %v", rec.DeniedOperations())
	}
}

func TestEscalationBurstGroupsByLastEndReason(t *testing.T) {
	density := domain.NewDensity(domain.Hour, 1)
	rec := domain.NewRecord()
	for i, lane := range []string{"a", "b", "c"} {
		at := totalsAt.Add(domain.Span(i) * domain.Minute)
		reason := domain.ProviderDown
		if lane == "c" {
			reason = domain.NoReply
		}
		rec = totalsApply(t, rec,
			domain.NewIssuedEntry(totalsStamp(lane, at, 1), totalsTheme, at.Add(domain.Hour)),
			domain.NewReapedEntry(totalsStamp(lane, at, 1), totalsTheme, reason, true).WithUsage(domain.NewMissingUsage("x")))
	}
	got, burst := rec.EscalationBurst(totalsAt.Add(3*domain.Minute), density)
	if !burst || got != domain.ProviderDown {
		t.Fatalf("同じ終了理由の2件で超えるはず: %v %q", burst, got)
	}
	if _, burst := rec.EscalationBurst(totalsAt.Add(2*domain.Hour), density); burst {
		t.Fatal("窓を過ぎても超えた")
	}
}

func TestThemeTriesFromTheMeasurement(t *testing.T) {
	rec := domain.NewRecord()
	limits := domain.DefaultLimits()
	for i := int64(1); i <= int64(limits.ThemeTries()); i++ {
		if cause, hit := limits.Reached(rec.Lane("a"), domain.StepDesign); hit {
			t.Fatalf("%d 回目の前に上限（%s）に当たった", i, cause)
		}
		at := totalsAt.Add(domain.Span(i) * domain.Minute)
		rec = totalsApply(t, rec, totalsRun("a", i, at, at, domain.Progressed, 0, 0)...)
	}
	if cause, hit := limits.Reached(rec.Lane("a"), domain.StepDesign); !hit || cause != domain.LimitReached || limits.ThemeTries() != 100 {
		t.Fatalf("合計 %d 回で上限に当たらない: %v %q", rec.Lane("a").Total(), hit, cause)
	}
	if _, hit := limits.WithThemeTries(101).Reached(rec.Lane("a"), domain.StepDesign); hit {
		t.Fatal("設定で上げた合計の上限の手前で当たった")
	}
}

func TestStepLimitsComeFromTheCaller(t *testing.T) {
	limits := domain.DefaultLimits().WithStep(domain.StepImplement, 5, 90*domain.Minute)
	if limits.StepTries(domain.StepImplement) != 5 || limits.StepLease(domain.StepImplement) != 90*domain.Minute {
		t.Fatal("入れたステップの値にならない")
	}
	if limits.StepTries(domain.StepReview) != 3 || limits.LeaseUntil(totalsAt, domain.StepReview) != totalsAt.Add(20*domain.Minute) {
		t.Fatal("入れていないステップの値が3回・20分でない")
	}
	same := limits.WithLease(domain.Minute)
	if same.StepLease(domain.StepImplement) != domain.Minute || same.StepLease(domain.StepReview) != domain.Minute || same.StepTries(domain.StepImplement) != 5 {
		t.Fatal("--lease がどのステップにも効かない・試行の上限が変わった")
	}
	for step, limit := range map[domain.StepID]int64{domain.StepImplement: 5, domain.StepReview: 3} {
		rec := domain.NewRecord()
		run := domain.NewRun(step, domain.NewTarget("t", ""), 1)
		for i := int64(1); i <= 5; i++ {
			at := totalsAt.Add(domain.Span(i) * domain.Minute)
			rec = totalsApply(t, rec, domain.NewIssuedEntry(totalsStamp("a", at, i), run, at.Add(domain.Hour)),
				domain.NewReapedEntry(totalsStamp("a", at, i), run, domain.NoReply, false))
			if cause, hit := limits.Reached(rec.Lane("a"), step); hit != (i >= limit) || (hit && cause != domain.LimitReached) {
				t.Errorf("%s の進みの無い試行 %d 回: 当たった %v（期待 %v）%q", step, i, hit, i >= limit, cause)
			}
			if _, hit := limits.Reached(rec.Lane("a"), domain.StepAccept); hit {
				t.Errorf("%s の試行 %d 回が、ほかのステップの上限に数えられた", step, i)
			}
		}
	}
}

func TestRepeatedDenialEscalates(t *testing.T) {
	rec := domain.NewRecord()
	for i := int64(1); i <= 2; i++ {
		rec = totalsApply(t, rec, domain.NewIssuedEntry(totalsStamp("a", totalsAt, i), totalsTheme, totalsAt.Add(domain.Hour)),
			domain.NewReapedEntry(totalsStamp("a", totalsAt, i), totalsTheme, domain.PermissionDenied, false).WithNote("git push").
				WithUsage(domain.NewMissingUsage("x")))
	}
	if cause, hit := domain.DefaultLimits().Reached(rec.Lane("a"), domain.StepDesign); !hit || cause != domain.RepeatedDenial {
		t.Fatalf("同じ断り2回で当たらない: %v %q", hit, cause)
	}
}

func TestRunEndedFoldsByOutcome(t *testing.T) {
	cases := []struct {
		decision domain.GateDecision
		closes   bool
		want     domain.LaneState
		tries    int
		done     int
	}{
		{domain.GatePass, false, domain.Pending, 0, 1},
		{domain.GatePass, true, domain.Closed, 0, 1},
		{domain.GateAbandon, false, domain.Closed, 0, 1},
		{domain.GateRedo, true, domain.Pending, 1, 0},
		{domain.GateBack, false, domain.Pending, 1, 0},
		{domain.GateAsk, false, domain.AwaitingAnswer, 0, 0},
	}
	for _, c := range cases {
		end, err := domain.NewJudgedEntry(totalsStamp("a", totalsAt, 1), totalsTheme, c.decision, c.closes, "{}")
		if err != nil {
			t.Fatal(err)
		}
		lane := totalsApply(t, domain.NewRecord(), domain.NewIssuedEntry(totalsStamp("a", totalsAt, 1), totalsTheme, totalsAt.Add(domain.Hour)),
			end.WithSeat("m", "").WithUsage(domain.NewUsage(1, 1, 1))).Lane("a")
		if lane.State() != c.want || lane.Tries() != c.tries || lane.Done() != c.done || lane.Open() {
			t.Errorf("%s（closes=%v）: %s 試行 %d 進み %d（期待 %s %d %d）", c.decision, c.closes, lane.State(), lane.Tries(), lane.Done(), c.want, c.tries, c.done)
		}
	}
}

func TestAbandonClosesOnlyThemeLanesWaitingForAPerson(t *testing.T) {
	ask, _ := domain.NewJudgedEntry(totalsStamp("a", totalsAt, 1), totalsTheme, domain.GateAsk, false, "{}") // WHY: 問う は知っている通過判定の値なので誤りを返さない
	rec := totalsApply(t, domain.NewRecord(), domain.NewIssuedEntry(totalsStamp("a", totalsAt, 1), totalsTheme, totalsAt.Add(domain.Hour)),
		ask.WithSeat("m", "").WithUsage(domain.NewUsage(1, 1, 1)))
	abandon := domain.NewInstructionEntry(totalsStamp("a", totalsAt, 0), domain.Abandon)
	if got := totalsApply(t, rec, abandon).Lane("a").State(); got != domain.Closed {
		t.Fatalf("答え待ちのテーマのレーンが閉じない: %s", got)
	}
	if _, err := domain.NewRecord().Apply(abandon); err == nil {
		t.Fatal("待ちのレーンを「やめる」で閉じられた")
	}
	round := domain.NewRun(domain.StepIntake, domain.NewTarget("", ""), 1)
	ask, _ = domain.NewJudgedEntry(totalsStamp("r1", totalsAt, 1), round, domain.GateAsk, false, "{}") // WHY: 問う は知っている通過判定の値なので誤りを返さない
	rec = totalsApply(t, domain.NewRecord(), domain.NewIssuedEntry(totalsStamp("r1", totalsAt, 1), round, totalsAt.Add(domain.Hour)),
		ask.WithSeat("m", "").WithUsage(domain.NewUsage(1, 1, 1)))
	if _, err := rec.Apply(domain.NewInstructionEntry(totalsStamp("r1", totalsAt, 0), domain.Abandon)); err == nil {
		t.Fatal("周のレーンを「やめる」で閉じられた")
	}
}

func TestAnswerStaysUntilTheStepProgresses(t *testing.T) {
	ask, err := domain.NewJudgedEntry(totalsStamp("a", totalsAt, 1), totalsTheme, domain.GateAsk, false, "{}")
	if err != nil {
		t.Fatal(err)
	}
	rec := totalsApply(t, domain.NewRecord(), domain.NewIssuedEntry(totalsStamp("a", totalsAt, 1), totalsTheme, totalsAt.Add(domain.Hour)),
		ask.WithSeat("m", "").WithUsage(domain.NewUsage(1, 1, 1)), domain.NewAnsweredEntry(totalsStamp("a", totalsAt, 0), `{"choice":"c"}`))
	if l := rec.Lane("a"); l.State() != domain.Pending || !l.Answer() {
		t.Fatalf("答えた後に答えが無い・待ちでない: %s %v", l.State(), l.Answer())
	}
	rec = totalsApply(t, rec, totalsRun("a", 2, totalsAt, totalsAt, domain.Reaped, 0, 0)...)
	if !rec.Lane("a").Answer() {
		t.Fatal("進まない試行で答えが消えた")
	}
	rec = totalsApply(t, rec, totalsRun("a", 3, totalsAt, totalsAt, domain.Progressed, 0, 0)...)
	if rec.Lane("a").Answer() {
		t.Fatal("ステップが進んでも答えが残った")
	}
}
