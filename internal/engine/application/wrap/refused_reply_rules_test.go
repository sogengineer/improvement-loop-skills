//declscope:core

package wrap

import (
	"strings"
	"testing"
	"unicode/utf8"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func refusedOrder(token int64) shape.Order {
	o := orderFor(domain.StepReview)
	o.Token, o.ResultPath = token, StepFile("/out", o.Lane, token, ResultSuffix)
	return o
}

func handedTo(t testing.TB, r *rig, o shape.Order) shape.Outcome {
	t.Helper()
	var got shape.Outcome
	r.deps.RenderBrief = func(_ domain.StepID, in BriefInputs) (string, error) {
		got = in.Refused
		return "依頼文", nil
	}
	mustRun(t, r, o)
	return got
}

func TestARefusedReplyReachesTheNextTryOfTheSameStepWhateverStopsInBetween(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		r := newRig(nil, nil, []string{"review.findings[0].severity は high／medium／low のどれか"})
		r.ag.reply = rapid.StringN(1, 60, -1).Draw(rt, "返答")
		first := refusedOrder(4)
		mustRun(t, r, first)

		run := domain.NewRun(domain.StepReview, domain.NewTarget("t", ""), 1)
		entries := []domain.Entry{domain.NewReapedEntry(domain.NewStamp(1, 1, "r1/t", 4), run, domain.ReplyRefused, false)}
		lost := false
		for i, n := 0, rapid.IntRange(0, 4).Draw(rt, "間の数"); i < n; i++ {
			stamp := domain.NewStamp(domain.Instant(2+i), 1, "r1/t", int64(5+i))
			switch between := rapid.SampledFrom([]string{"上限の待ち", "時間切れ", "もう一度", "よそのレーンの通過判定", "通過判定"}).Draw(rt, "間"); between {
			case "上限の待ち":
				entries = append(entries, domain.NewDeferredEntry(stamp, run, domain.UsageLimit, 9))
			case "時間切れ":
				entries = append(entries, domain.NewReapedEntry(stamp, run, domain.LeaseExpired, false))
			case "もう一度":
				entries = append(entries, domain.NewInstructionEntry(stamp, domain.Retry))
			default:
				if between == "通過判定" {
					lost = true
				} else {
					stamp = domain.NewStamp(stamp.At(), 1, "r1/u", stamp.Token())
				}
				e, err := domain.NewJudgedEntry(stamp, run, domain.GateBack, false, "{}")
				if err != nil {
					rt.Fatal(err)
				}
				entries = append(entries, e)
			}
		}
		r.deps.Entries = func() ([]domain.Entry, error) { return entries, nil }
		got := handedTo(t, r, refusedOrder(20))
		want := r.ag.reply
		if lost {
			want = ""
		}
		if got.Reply != want || (got.Reply != "") != (len(got.Refusal) > 0) {
			rt.Fatalf("渡った返答 %q・理由 %v（ほしい返答 %q）", got.Reply, got.Refusal, want)
		}
	})
}

func TestAnOlderRefusedReplyIsNotHandedOverWhenTheNewestCannotBeRead(t *testing.T) {
	r := newRig(nil, nil, []string{"形が違う"})
	mustRun(t, r, refusedOrder(4))
	run := domain.NewRun(domain.StepReview, domain.NewTarget("t", ""), 1)
	r.deps.Entries = func() ([]domain.Entry, error) {
		return []domain.Entry{domain.NewReapedEntry(domain.NewStamp(1, 1, "r1/t", 4), run, domain.ReplyRefused, false),
			domain.NewReapedEntry(domain.NewStamp(2, 1, "r1/t", 5), run, domain.ReplyRefused, false)}, nil
	}
	if got := handedTo(t, r, refusedOrder(6)); got.Reply != "" {
		t.Fatalf("1つ前の返答が渡った: %q", got.Reply)
	}
}

func TestALongThemeNameIsCutToTheTitleLengthGitHubAccepts(t *testing.T) {
	r := newRig(checkedOn("tree0"), nil, nil)
	o := orderFor(domain.StepPublish)
	o.Theme = strings.Repeat("長", 300)
	mustRun(t, r, o)
	if r.pub.title != strings.Repeat("長", 256) {
		t.Fatalf("PR の題が %d 字", utf8.RuneCountInString(r.pub.title))
	}
}

func TestARefusedReplyOfAnotherStepIsNotHandedOver(t *testing.T) {
	r := newRig(nil, nil, []string{"形が違う"})
	mustRun(t, r, refusedOrder(4))
	run := domain.NewRun(domain.StepDesign, domain.NewTarget("t", ""), 1)
	r.deps.Entries = func() ([]domain.Entry, error) {
		return []domain.Entry{domain.NewReapedEntry(domain.NewStamp(1, 1, "r1/t", 4), run, domain.ReplyRefused, false)}, nil
	}
	if got := handedTo(t, r, refusedOrder(5)); got.Reply != "" {
		t.Fatalf("ほかのステップの返答が渡った: %q", got.Reply)
	}
}
