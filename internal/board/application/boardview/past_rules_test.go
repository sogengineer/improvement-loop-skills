//declscope:core

package boardview_test

import (
	"reflect"
	"strconv"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: 記号は使い回し、文と条件の数は出すたびに変える。後の記録を引けば、必ず別の中身になる
type teller struct {
	t    *rapid.T
	said int
}

func (w *teller) word() string {
	w.said++
	return "文" + strconv.Itoa(w.said) + "番"
}

func (w *teller) step(id domain.StepID) result.Step {
	switch id {
	case domain.StepDesign:
		out := &result.Design{Premises: []result.Premise{{Claim: w.word()}}, Slices: []result.SlicePlan{{ID: "s1", Title: w.word()}}}
		for _, c := range []string{"c1", "c2", "c3"}[:rapid.IntRange(1, 3).Draw(w.t, "criteria")] {
			out.Criteria = append(out.Criteria, result.Criterion{ID: c, Text: w.word(), Verify: "t"})
		}
		return result.Step{Design: out}
	case domain.StepImplement:
		actions := rapid.SliceOfN(rapid.SampledFrom([]string{"fixed", "rebutted"}), 2, 2).Draw(w.t, "actions")
		return result.Step{Implement: &result.Implement{Files: []string{w.word()}, Handoff: result.Handoff{Notes: w.word()},
			Replies: []result.FindingReply{{Finding: "f1", Action: actions[0], Evidence: w.word()}, {Finding: "f2", Action: actions[1], Evidence: w.word()}}}}
	case domain.StepReview:
		return result.Step{Review: &result.Review{Findings: []result.Finding{
			{ID: "f1", Severity: "high", Text: w.word()}, {ID: "f2", Severity: "medium", Text: w.word()}}}}
	case domain.StepAccept:
		out := &result.Accept{}
		// WHY: 返答の形の検査は設計の記号と照らさないので、設計に無い条件の判定（c9）も記録に入る
		for _, c := range []string{"c1", "c2", "c3", "c9"} {
			if rapid.Bool().Draw(w.t, "asked") {
				out.Criteria = append(out.Criteria, result.CriterionVerdict{ID: c,
					Verdict: rapid.SampledFrom([]string{"met", "unmet"}).Draw(w.t, "verdict"), Evidence: rapid.SampledFrom([]string{"", "証拠"}).Draw(w.t, "evidence")})
			}
		}
		return result.Step{Accept: out}
	}
	return result.Step{Check: &result.Check{Tree: "T1", Failures: w.word()}}
}

// WHY: 道は読むたびに記録から作り直す。済んだ駅が後の記録で替わると、前に見た物と違う字が出る
func TestAPastStationNeverChangesAsTheRecordGrows(t *testing.T) {
	const lane = "r1/甲"
	steps := []domain.StepID{domain.StepDesign, domain.StepImplement, domain.StepCheck, domain.StepReview, domain.StepAccept}
	rapid.Check(t, func(t *rapid.T) {
		r, w := newRecord(t, 1), &teller{t: t}
		r.intake("r1", "甲")
		r.run(lane, domain.StepDesign, 1, domain.GatePass, w.step(domain.StepDesign))
		var before boardview.ThemeDetail
		last, stations := domain.StepDesign, 1
		for _, id := range rapid.SliceOfN(rapid.SampledFrom(steps), 1, 16).Draw(t, "steps") {
			// WHY: 同じステップが続くと同じ駅に入るので、いま実行が入った駅は比べない
			if id != last {
				last, stations = id, stations+1
			}
			r.run(lane, id, 1, rapid.SampledFrom([]domain.GateDecision{domain.GatePass, domain.GateBack, domain.GateRedo}).Draw(t, "decision"), w.step(id))
			now, ok := boardview.Detail(boardview.Snapshot{Entries: r.entries, Held: true}, r.at, lane, nil)
			if !ok {
				t.Fatal("テーマの中身が無い")
			}
			for i := 0; i < min(stations-1, len(before.Handoffs)); i++ {
				was := before.Handoffs[i]
				// WHY: 今の駅の終わり方だけは、次の駅へ進んだときに決まる
				if before.Path[i].State == "here" {
					was.End, was.Back = now.Handoffs[i].End, now.Handoffs[i].Back
				}
				if !reflect.DeepEqual(was, now.Handoffs[i]) {
					t.Fatalf("%d 番の駅（%s）が、後の %s で替わった:\n前 %+v\n今 %+v", i, now.Path[i].Step, id, was, now.Handoffs[i])
				}
			}
			before = now
		}
	})
}

// WHY: 件数と箇条を別に数えると、「条件が0件 足りない」と出て、何を直すのかが分からない
func TestTheCountOfLackingCriteriaIsTheListedOnes(t *testing.T) {
	const lane = "r1/甲"
	rapid.Check(t, func(t *rapid.T) {
		r, w := newRecord(t, 1), &teller{t: t}
		r.intake("r1", "甲")
		design, accept := w.step(domain.StepDesign), w.step(domain.StepAccept)
		r.run(lane, domain.StepDesign, 1, domain.GatePass, design)
		r.run(lane, domain.StepAccept, 1, domain.GateBack, accept)
		r.run(lane, domain.StepImplement, 1, domain.GatePass, w.step(domain.StepImplement))
		// WHY: 後の設計は条件の数も変わる。戻した理由は、受け入れが見た設計のまま
		r.run(lane, domain.StepDesign, 1, domain.GatePass, w.step(domain.StepDesign))
		d, _ := boardview.Detail(boardview.Snapshot{Entries: r.entries, Held: true}, r.at, lane, nil)
		asked, judged, lacking := map[string]bool{}, 0, 0
		for _, c := range accept.Accept.Criteria {
			asked[c.ID] = true
			if c.Verdict != "met" {
				judged++
			}
			if c.Verdict != "met" || c.Evidence == "" {
				lacking++
			}
		}
		for _, c := range design.Design.Criteria {
			if !asked[c.ID] {
				lacking++
			}
		}
		unmet := itemsOf(d.Handoffs[1].Sent, "unmet")
		if back := d.Handoffs[1].Back; back == nil || back.Count != unmet || unmet != lacking {
			t.Fatalf("戻した理由 %+v、並ぶ条件 %d、足りない条件 %d", back, unmet, lacking)
		}
		if fix := itemsOf(d.Handoffs[2].Received, "fix"); fix != judged {
			t.Fatalf("実装が受け取った直すこと %d、依頼文に載る「満たさない」の判定 %d", fix, judged)
		}
	})
}

// WHY: 同じ文は1つにまとめて並べる。まとめる前の数を理由に出すと、並びと食い違う
func TestTheReasonForGoingBackCountsWhatIsListed(t *testing.T) {
	const lane = "r1/甲"
	text := rapid.SampledFrom([]string{"一つ目の文", "二つ目の文"})
	rapid.Check(t, func(t *rapid.T) {
		r := newRecord(t, 1)
		r.intake("r1", "甲")
		design, review, accept := &result.Design{}, &result.Review{}, &result.Accept{}
		for _, id := range []string{"1", "2", "3"} {
			design.Criteria = append(design.Criteria, result.Criterion{ID: id, Text: text.Draw(t, "criterion"), Verify: "t"})
			review.Findings = append(review.Findings, result.Finding{ID: id,
				Severity: rapid.SampledFrom([]string{"high", "medium", "low"}).Draw(t, "severity"), Text: text.Draw(t, "finding")})
			accept.Criteria = append(accept.Criteria, result.CriterionVerdict{ID: id, Verdict: "unmet"})
		}
		r.run(lane, domain.StepDesign, 1, domain.GatePass, result.Step{Design: design})
		r.run(lane, domain.StepReview, 1, domain.GateBack, result.Step{Review: review})
		r.run(lane, domain.StepAccept, 1, domain.GateBack, result.Step{Accept: accept})
		d, _ := boardview.Detail(boardview.Snapshot{Entries: r.entries, Held: true}, r.at, lane, nil)
		found, lacking := d.Handoffs[1], d.Handoffs[2]
		if listed := itemsOf(found.Sent, "severe") + itemsOf(found.Sent, "findings"); found.Back == nil || found.Back.Count != listed {
			t.Fatalf("レビューの戻した理由 %+v、並ぶ指摘 %d", found.Back, listed)
		}
		if listed := itemsOf(lacking.Sent, "unmet"); lacking.Back == nil || lacking.Back.Count != listed || listed == 0 {
			t.Fatalf("受け入れの戻した理由 %+v、並ぶ条件 %d", lacking.Back, listed)
		}
	})
}

// WHY: 受け取ったものが0件だと、起こした公開の駅が「まだ始まっていません」と出る
func TestAPullBodyWithoutBulletsIsStillHandedOver(t *testing.T) {
	const lane = "r1/甲"
	r := newRecord(t, 1)
	r.intake("r1", "甲")
	r.run(lane, domain.StepDesign, 1, domain.GatePass, designResult(one))
	r.run(lane, domain.StepAccept, 1, domain.GatePass, result.Step{Accept: &result.Accept{PullBodyText: "## 見出し\n\n文だけの本文。\n",
		Criteria: []result.CriterionVerdict{{ID: "c", Verdict: "met", Evidence: "証拠"}}}})
	r.run(lane, domain.StepPublish, 1, domain.GateBack, result.Step{Publish: &result.Publish{Refused: "x"}})
	d := r.detail(t, lane)
	for at, groups := range map[int][]boardview.Group{1: d.Handoffs[1].Sent, 2: d.Handoffs[2].Received} {
		found := false
		for _, g := range groups {
			found = found || g.Kind == "pull_body" && len(g.Items) == 0
		}
		if !found {
			t.Fatalf("%d 番の駅に PR の本文が無い: %+v", at, groups)
		}
	}
}

func itemsOf(groups []boardview.Group, kind string) int {
	n := 0
	for _, g := range groups {
		if g.Kind == kind {
			n += len(g.Items)
		}
	}
	return n
}
