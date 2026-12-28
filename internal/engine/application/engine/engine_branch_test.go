//declscope:core

package engine

import (
	"context"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestTheRecordedBranchNamesThePullAndOldRecordsKeepTheirName(t *testing.T) {
	for _, c := range []struct{ branch, want string }{
		{"", "feature/r1-t-4972f97f70"},
		{"tell-user-save-failed", "feature/tell-user-save-failed"},
	} {
		f := newFakeFiles()
		hub := &fakeHub{states: map[string]string{}}
		var asked []string
		e := testEngine(f).WithFollow(FollowOptions{Fetch: hub.fetch, Pull: func(_ context.Context, b string) (string, error) {
			asked = append(asked, b)
			return "", nil
		}})
		entries := []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "d", 1)}
		for i := 0; i < 20; i++ {
			tickets := mustTickets(t, e, entries)
			if len(tickets) == 0 {
				break
			}
			tk := tickets[0]
			entries = runTicket(t, e, f, entries, tk, func(o shape.Order) shape.Outcome {
				if o.Theme != "" {
					if got := wrap.ThemeBranch(o); got != c.want {
						t.Fatalf("%s の入力のブランチ %s（%s のはず）", o.Step, got, c.want)
					}
					if o.Cwd != "/wt/p-"+wrap.LaneName(tk.Lane) {
						t.Fatalf("%s の作業の場所が変わった: %s", o.Step, o.Cwd)
					}
				}
				r := happy(o)
				if o.Step == domain.StepIntake {
					r.Result.Intake.Requests[0].Branch = c.branch
				}
				return r
			})
		}
		e.Follow(context.Background(), entries, entries[len(entries)-1].At())
		if len(asked) != 1 || asked[0] != c.want {
			t.Fatalf("追いが聞いた先 %v（%s のはず）", asked, c.want)
		}
	}
}

// WHY: 同じテーマの2件目が落ちると、設計はその困りごとを知らないまま進む
func TestEveryRequestOfAThemeReachesTheDesignBriefWithItsWhy(t *testing.T) {
	raw, err := encodeResult(&result.Step{Intake: &result.Intake{Requests: []result.Request{
		{ID: "q1", Title: "一件目", Source: "human", Verdict: "adopt", Theme: "t", Why: "保存に返事が無い\n場面がある"},
		{ID: "q2", Title: "二件目", Source: "ai", Verdict: "adopt", Theme: "t", Why: "合計が出ない"},
		{ID: "q3", Title: "別のテーマ", Source: "ai", Verdict: "adopt", Theme: "u", Why: "混ぜない"}}}})
	if err != nil {
		t.Fatal(err)
	}
	end, err := domain.NewJudgedEntry(domain.NewStamp(1, 1, "r1", 1), domain.NewRun(domain.StepIntake, domain.NewTarget("", ""), 1), domain.GatePass, false, raw)
	if err != nil {
		t.Fatal(err)
	}
	got := adoptedRequest([]domain.Entry{end}, 1, "t")
	for _, want := range []string{"q1 一件目", "なぜ: 保存に返事が無い 場面がある", "q2 二件目", "なぜ: 合計が出ない"} {
		if !strings.Contains(got, want) {
			t.Fatalf("%q が無い:\n%s", want, got)
		}
	}
	if strings.Contains(got, "混ぜない") {
		t.Fatal(got)
	}
}
