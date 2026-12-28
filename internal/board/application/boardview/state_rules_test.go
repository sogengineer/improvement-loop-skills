//declscope:core

package boardview_test

import (
	"regexp"
	"slices"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

var screenSymbol = regexp.MustCompile("[`]|[A-Za-z0-9_-]+/[A-Za-z0-9_./-]+|\\.(go|ts|py|json|md)\\b|\\b[0-9a-f]{7,40}\\b")

var words = []string{"保存", "（src/a.go）", "a/b", "`x`", "0123abcdef", " ", "(x.md)", "（", "）", "a.go.go", "deadbeef", "/"}

func rulesTitle(t *rapid.T) string {
	out := ""
	for _, w := range rapid.SliceOfN(rapid.SampledFrom(words), 0, 5).Draw(t, "words") {
		out += w
	}
	return out
}

// WHY: PR の公開は PR の状態が無いと通らないので、状態の無い「通す」は現れない
func rulesResult(t *rapid.T, passed domain.StepID) result.Step {
	files := rapid.SliceOfN(rapid.SampledFrom([]string{"a", "b", "c"}), 0, 2).Draw(t, "files")
	states := []string{"", "draft", "open", "merged", "closed"}
	if passed == domain.StepPublish {
		return result.Step{Publish: &result.Publish{State: rapid.SampledFrom(states[1:]).Draw(t, "pr"), Number: 1}}
	}
	state := rapid.SampledFrom(states).Draw(t, "pr")
	switch rapid.IntRange(0, 4).Draw(t, "kind") {
	case 0:
		return designResult(result.SlicePlan{ID: "s1", Files: files}, result.SlicePlan{ID: "s2", Needs: []string{"s1"}})
	case 1:
		return result.Step{Implement: &result.Implement{Files: files}}
	case 2:
		return result.Step{Publish: &result.Publish{State: state, Number: 1}}
	case 3:
		return result.Step{Questions: []result.Question{{ID: "q", Title: "問い"}}}
	}
	return result.Step{Review: &result.Review{}}
}

// WHY: エンジンは前の周が閉じるまで次の周を始めないので、その前の r2 の行は現れない
func rulesStep(t *rapid.T, r *record, lanes []string) {
	if r.view(boardview.Snapshot{}).Round.Number == 1 {
		lanes = lanes[:len(lanes)-1]
	}
	lane := rapid.SampledFrom(lanes).Draw(t, "lane")
	steps := []domain.StepID{domain.StepDesign, domain.StepImplement, domain.StepCheck, domain.StepReview, domain.StepAccept, domain.StepPublish}
	if lane == "r1" || lane == "r2" {
		steps = []domain.StepID{domain.StepIntake, domain.StepRetro}
	}
	id := rapid.SampledFrom(steps).Draw(t, "step")
	r.at += domain.Instant(rapid.IntRange(0, 90).Draw(t, "minutes")) * minute
	switch rapid.IntRange(0, 6).Draw(t, "entry") {
	case 0:
		r.issue(lane, id)
	case 1:
		if l := r.rec.Lane(lane); l.Open() {
			r.end(lane, rapid.SampledFrom(domain.GateDecisions()).Draw(t, "decision"), rulesResult(t, l.Run().Step()))
		}
	case 2:
		r.add(domain.NewEscalatedEntry(r.stamp(lane, 0), rapid.SampledFrom(domain.EscalationCauses()).Draw(t, "cause"), domain.NoReply, 0))
	case 3:
		r.add(domain.NewInstructionEntry(r.stamp(lane, 0), rapid.SampledFrom([]domain.Instruction{domain.Retry, domain.Abandon}).Draw(t, "instruction")))
	case 4:
		r.add(domain.NewAnsweredEntry(r.stamp(lane, 0), `{"question":"q"}`))
	default:
		if r.issue(lane, id) {
			r.end(lane, domain.GatePass, rulesResult(t, id))
		}
	}
}

func rulesRecord(t *rapid.T) *record {
	r := newRecord(t, rapid.IntRange(1, 2).Draw(t, "rounds"))
	name := rulesTitle(t) + "甲"
	r.intake("r1", name, "乙", "丙")
	lanes := []string{"r1", "r1/乙", "r1/丙", "r1/乙/s1", "r1/乙/s2", "r1/乙/main-1", "r1/丙/main-1", "r2"}
	for range rapid.SliceOfN(rapid.Just(0), 0, 40).Draw(t, "length") {
		rulesStep(t, r, lanes)
	}
	return r
}

func rulesTexts(v boardview.View) []string {
	var out []string
	for _, th := range v.Themes {
		out = append(out, th.Title)
		if th.AbandonedWhy != nil {
			out = append(out, *th.AbandonedWhy)
		}
	}
	for _, d := range v.Deferred {
		out = append(out, d.Title, d.Reconsider)
	}
	return out
}

func rulesDetail(t *rapid.T, d boardview.ThemeDetail) {
	walked := 0
	for _, p := range d.Path {
		if p.State != "ahead" {
			walked++
		}
	}
	if len(d.Handoffs) != walked {
		t.Fatalf("道の済みと今の駅 %d と受け渡し %d が違う", walked, len(d.Handoffs))
	}
	for i, h := range d.Handoffs {
		if h.Back != nil && (h.End == nil || *h.End != "back") {
			t.Fatalf("戻していないステップに戻した理由がある: %+v", h)
		}
		if h.End != nil && !slices.Contains([]string{"pass", "back", "ask", "abandon"}, *h.End) {
			t.Fatalf("知らない終わり %q", *h.End)
		}
		for _, g := range append(slices.Clone(h.Received), h.Sent...) {
			if g.From != nil && g.From.At != nil && (*g.From.At < 0 || *g.From.At > i) {
				t.Fatalf("%d 番の受け渡しが、道の外か先の駅 %d を指す", i, *g.From.At)
			}
			for _, item := range g.Items {
				if screenSymbol.MatchString(item) {
					t.Fatalf("項目に記号が残る: %q", item)
				}
			}
		}
	}
}

// WHY: 道は開いたテーマの口にしか無いので、カードのステップとはそこで突き合わせる
func rulesHere(t *rapid.T, r *record, held bool, th boardview.Theme) {
	detail, ok := boardview.Detail(boardview.Snapshot{Entries: r.entries, Held: held}, r.at, th.Lane, nil)
	if !ok {
		t.Fatalf("カードのテーマの中身が無い: %+v", th)
	}
	rulesDetail(t, detail)
	here := 0
	for _, p := range detail.Path {
		if p.State != "here" {
			continue
		}
		here++
		if p.Step != th.Step {
			t.Fatalf("今の駅 %s とステップ %s が違う: %+v", p.Step, th.Step, th)
		}
	}
	if here > 1 {
		t.Fatalf("今の駅が %d", here)
	}
}

func TestAGoneRunnerHasNoRunningWork(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		r := rulesRecord(t)
		v := boardview.Build(boardview.Snapshot{Entries: r.entries}, r.at)
		if v.Runner.Running != 0 {
			t.Fatalf("ランナーがいないのに実行中 %d（%s）", v.Runner.Running, v.Runner.State)
		}
	})
}

func TestAnyRecordKeepsTheViewConsistent(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		r := rulesRecord(t)
		held := rapid.Bool().Draw(t, "held")
		v := boardview.Build(boardview.Snapshot{Entries: r.entries, Held: held}, r.at)
		turns, orders := len(engine.YourTurns(r.entries, held)), map[int]bool{}
		for _, th := range v.Themes {
			rulesHere(t, r, held, th)
			if len(th.PRs) > 0 && th.PRs[0].Order != nil {
				if orders[*th.PRs[0].Order] {
					t.Fatalf("順が重なる: %d", *th.PRs[0].Order)
				}
				orders[*th.PRs[0].Order] = true
			}
		}
		if v.Turns != turns {
			t.Fatalf("画面の件数 %d と loopctl status の件数 %d が違う", v.Turns, turns)
		}
		for i := 1; i <= len(orders); i++ {
			if !orders[i] {
				t.Fatalf("順が1からの続きでない: %v", orders)
			}
		}
		for _, text := range rulesTexts(v) {
			if screenSymbol.MatchString(text) {
				t.Fatalf("文に記号が残る: %q", text)
			}
		}
	})
}
