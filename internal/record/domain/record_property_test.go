//declscope:namespace property

package domain_test

import (
	"fmt"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const propertyAt = domain.Instant(1797552000000)

func TestRecordRefoldsAndRefusesStaleTokens(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		rec := domain.NewRecord()
		var accepted []domain.Entry
		for i := rapid.IntRange(1, 80).Draw(r, "lines"); i > 0; i-- {
			e := propertyEntry(r, rec)
			next, err := rec.Apply(e)
			if err != nil {
				if fmt.Sprint(next) != fmt.Sprint(rec) {
					r.Fatalf("受け付けない行で記録が変わった")
				}
				continue
			}
			if e.Kind() == domain.Issued && (rec.Halted() || rec.Stall() != "") {
				r.Fatalf("ループを止めている・ループ全体のエスカレーションの間に起こした")
			}
			if (e.Kind() == domain.RunEnded || e.Kind() == domain.Spawned || e.Kind() == domain.CheckRan) && !rec.Lane(e.Lane()).Open() {
				r.Fatalf("開いていないレーンの番号の行を受け付けた: %s", e.Kind())
			}
			if (e.Kind() == domain.RunEnded || e.Kind() == domain.Spawned) && e.Token() != rec.Lane(e.Lane()).Token() {
				r.Fatalf("古いフェンシングトークンの行を受け付けた: %s %d", e.Kind(), e.Token())
			}
			for _, name := range next.Names() {
				propertyCheckStep(r, e, rec.Lane(name), next.Lane(name))
			}
			accepted = append(accepted, e)
			rec = next
		}
		refolded, bad := domain.FoldRecord(accepted)
		if len(bad) > 0 || fmt.Sprint(refolded) != fmt.Sprint(rec) {
			r.Fatalf("受け付けた行を読み直すと同じ状態にならない")
		}
	})
}

func TestOpenTokenCanAlwaysBeClosed(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		rec := domain.NewRecord()
		for i := rapid.IntRange(1, 60).Draw(r, "lines"); i > 0; i-- {
			if next, err := rec.Apply(propertyEntry(r, rec)); err == nil {
				rec = next
			}
			for _, name := range rec.Names() {
				lane := rec.Lane(name)
				if !lane.Open() {
					continue
				}
				stamp := domain.NewStamp(propertyAt, 1, name, lane.Token())
				if _, err := rec.Apply(domain.NewIssuedEntry(domain.NewStamp(propertyAt, 1, name, lane.Token()+1), lane.Run(), propertyAt)); err == nil {
					r.Fatalf("開いている番号のまま次の番号を出せた")
				}
				reaped := domain.NewReapedEntry(stamp, lane.Run(), domain.RunnerGone, rapid.Bool().Draw(r, "occupied")).WithUsage(domain.NewMissingUsage("x"))
				next, err := rec.Apply(reaped)
				if err != nil {
					r.Fatalf("開いている番号の「実行の終わり」を受け付けない: %v", err)
				}
				if next.Lane(name).Open() {
					r.Fatalf("「実行の終わり」の後も番号が開いている")
				}
			}
		}
	})
}

func TestInstructionsMatchWhatTheRecordAccepts(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		rec := domain.NewRecord()
		for i := rapid.IntRange(1, 60).Draw(r, "lines"); i > 0; i-- {
			if next, err := rec.Apply(propertyEntry(r, rec)); err == nil {
				rec = next
			}
			for _, name := range rec.Names() {
				lane := rec.Lane(name)
				shown := map[domain.Instruction]bool{}
				for _, i := range lane.Instructions() {
					shown[i] = true
				}
				for _, i := range []domain.Instruction{domain.Retry, domain.Abandon} {
					_, err := rec.Apply(domain.NewInstructionEntry(domain.NewStamp(propertyAt, 1, name, 0), i))
					if shown[i] != (err == nil) {
						r.Fatalf("指示 %s: ボタンを出したか %v、記録が受けたか %v（%s）", i, shown[i], err == nil, lane.State())
					}
				}
			}
		}
	})
}

func propertyCheckStep(t *rapid.T, e domain.Entry, a, b domain.Lane) {
	closedBy := (e.Kind() == domain.RunEnded && e.Closes() && a.Open()) ||
		(e.Kind() == domain.InstructionKind && e.Instruction() == domain.Abandon && (a.State() == domain.Escalated || a.State() == domain.AwaitingAnswer))
	switch {
	case b.Open() != (b.State() == domain.Running) || (b.Group().Pgid() != 0 && !b.Open()):
		t.Fatalf("記録を畳んだ状態が食い違う: %s", b.State())
	case (b.State() == domain.Escalated) != (b.Cause() != ""):
		t.Fatalf("エスカレーション済みとその訳が食い違う: %s %q", b.State(), b.Cause())
	case a.State() == domain.Closed && fmt.Sprint(a) != fmt.Sprint(b):
		t.Fatalf("閉じたレーンが変わった")
	case b.State() == domain.Closed && a.State() != domain.Closed && !closedBy:
		t.Fatalf("2.3 の道でない行でレーンが閉じた: %s（%s から）", e.Kind(), a.State())
	case (b.Done() != a.Done() || b.Rescheduled() > a.Rescheduled() || (b.State() == domain.AwaitingAnswer && a.State() != domain.AwaitingAnswer)) &&
		(!a.Open() || b.Open()):
		t.Fatalf("開いている番号の外から返答が入った")
	case b.Token() != a.Token() && (b.Token() != a.Token()+1 || !b.Open() || a.Open()):
		t.Fatalf("番号が1つずつ増えていない: %d→%d", a.Token(), b.Token())
	case a.Open() && b.Open() && a.Group().Pgid() != 0 && a.Group() != b.Group():
		t.Fatalf("記録した組の番号が書き換わった")
	}
}

func propertyEntry(r *rapid.T, rec domain.Record) domain.Entry {
	lane := rapid.SampledFrom([]string{"r1/a", "r1"}).Draw(r, "lane")
	token := rec.Lane(lane).Token() + int64(rapid.IntRange(-1, 1).Draw(r, "token_offset"))
	stamp := domain.NewStamp(propertyAt, 1, lane, token)
	theme := map[string]string{"r1/a": "a", "r1": ""}[lane]
	run := domain.NewRun(rapid.SampledFrom(domain.StepIDs()).Draw(r, "step"), domain.NewTarget(theme, ""), 1)
	usage := rapid.SampledFrom([]domain.Usage{domain.NewUsage(1, 2, 3), domain.NewMissingUsage("x")}).Draw(r, "usage")
	switch rapid.IntRange(0, 10).Draw(r, "kind") {
	case 0:
		return domain.NewIssuedEntry(stamp, run, propertyAt.Add(domain.Hour)).WithPlace("/wt", []string{"/wt"})
	case 1:
		return domain.NewSpawnedEntry(stamp, domain.NewGroup(rapid.IntRange(0, 2).Draw(r, "pgid"), "s"))
	case 2:
		return propertyEnd(r, stamp, run).WithUsage(usage)
	case 3:
		return domain.NewCheckRanEntry(stamp, "go", "t", rapid.Bool().Draw(r, "passed"), 1, "")
	case 4:
		cause := rapid.SampledFrom([]domain.EscalationCause{domain.LimitReached, domain.Occupied, ""}).Draw(r, "cause")
		return domain.NewEscalatedEntry(stamp, cause, domain.NoReply, 0)
	case 5:
		return domain.NewAnsweredEntry(stamp, `{"question":"q","choice":"c"}`)
	case 6:
		return domain.NewWokeEntry(stamp)
	case 7:
		return domain.NewBootedEntry(propertyAt, rapid.Bool().Draw(r, "resume"))
	case 8:
		cause := rapid.SampledFrom([]domain.EscalationCause{domain.RestartBurst, domain.UnreadableLines, domain.PreflightDenied}).Draw(r, "stall")
		return domain.NewEscalatedEntry(domain.NewStamp(propertyAt, 0, "", 0), cause, "", 2)
	case 9:
		return domain.NewLoopStartedEntry(propertyAt, "v", "d", 2)
	}
	instruction := rapid.SampledFrom(domain.Instructions()).Draw(r, "instruction")
	if instruction == domain.Halt {
		stamp = domain.NewStamp(propertyAt, 0, "", 0)
	}
	return domain.NewInstructionEntry(stamp, instruction)
}

func propertyEnd(r *rapid.T, stamp domain.Stamp, run domain.Run) domain.Entry {
	switch rapid.IntRange(0, 2).Draw(r, "end") {
	case 0:
		e, err := domain.NewJudgedEntry(stamp, run, rapid.SampledFrom(domain.GateDecisions()).Draw(r, "decision"), rapid.Bool().Draw(r, "closes"), "{}")
		if err != nil {
			r.Fatalf("通過判定の値の行を作れない: %v", err)
		}
		return e
	case 1:
		return domain.NewDeferredEntry(stamp, run, domain.UsageLimit, propertyAt.Add(domain.Minute))
	}
	return domain.NewReapedEntry(stamp, run, domain.PermissionDenied, rapid.Bool().Draw(r, "occupied")).WithNote("rm -rf")
}
