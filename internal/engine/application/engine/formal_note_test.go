//declscope:core

package engine

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func formalNoteBody(t *testing.T, l message.Language, check *result.FormalCheck) string {
	t.Helper()
	design := wiringText(t, result.Step{Design: &result.Design{FormalCheck: check}})
	entries := []domain.Entry{wiringEnd(t, "r1/t", domain.StepDesign, domain.GatePass, 1, design)}
	return pullBody(l, wrap.BriefInputs{Order: shape.Order{Round: 1, Theme: "t"}, Entries: entries})
}

func TestThePullBodyTellsWhetherTheDesignWasFormallyVerified(t *testing.T) {
	checked := &result.FormalCheck{Verdict: "checked", Reason: "ロックがある", Target: "ロックの取り合い", Method: "tla", Range: "担当2つ\nまで",
		Properties:      []result.FormalProperty{{Text: "同時に持つのは1つ"}},
		Counterexamples: []result.Counterexample{{Order: "取る→切れる→取る", State: "fixed"}, {Order: "再開が重なる", State: "fixed"}},
		NotChecked:      []string{"時計のずれ"}}
	notNeeded := &result.FormalCheck{Verdict: "not_needed", Reason: "文言だけ\nの変更"}
	skipped := &result.FormalCheck{Verdict: "skipped", Skip: "no_docker", Reason: "r"}
	for _, c := range []struct {
		name   string
		check  *result.FormalCheck
		ja, en string
	}{
		{"調べた", checked, `## 形式検証（設計の段階）

設計を写した仕様の上で、起きうる順番を機械に調べさせました。反例は 2 件で、2 件とも実装の前に設計を直しました。
調べたのは設計で、実際のコードではありません。実際のコードは、性質ごとの試験で確かめています。

- 形式検証をした理由: ロックがある
- 調べた対象: ロックの取り合い
- 調べた範囲: 担当2つ まで

<details><summary>調べた性質・反例・調べていない物</summary>

- 性質: 同時に持つのは1つ
- 反例: 取る→切れる→取る（設計を直した）
- 反例: 再開が重なる（設計を直した）
- 調べていない物: 時計のずれ

</details>`, `## Formal verification (design stage)

A machine explored the possible orderings on a specification copied from the design. There were 2 counterexamples, and the design was fixed for all 2 before implementation.
What was checked is the design, not the actual code. The actual code is verified by a test for each property.

- Why it was verified: ロックがある
- What was checked: ロックの取り合い
- Range checked: 担当2つ まで

<details><summary>Properties checked, counterexamples, and what was not checked</summary>

- Property: 同時に持つのは1つ
- Counterexample: 取る→切れる→取る (design fixed)
- Counterexample: 再開が重なる (design fixed)
- Not checked: 時計のずれ

</details>`},
		{"要らない", notNeeded, "## 形式検証（設計の段階）\n\n形式検証はしていません。要らないと判断しました。理由: 文言だけ の変更",
			"## Formal verification (design stage)\n\nFormal verification was not run: it was judged unnecessary. Reason: 文言だけ の変更"},
		{"飛ばした", skipped, "## 形式検証（設計の段階）\n\n形式検証は飛ばしました。理由: Docker が無いか、動いていません。順番の穴は、機械では調べていません。",
			"## Formal verification (design stage)\n\nFormal verification was skipped. Reason: Docker is missing or not running. Ordering gaps were not checked by machine."},
	} {
		for l, want := range map[message.Language]string{message.Japanese: c.ja, message.English: c.en} {
			base := strings.TrimRight(formalNoteBody(t, l, nil), "\n")
			if got := formalNoteBody(t, l, c.check); got != base+"\n\n"+want+"\n" {
				t.Errorf("%s %s の本文:\n%s", c.name, l, got)
			}
		}
	}
}

func TestThePullBodyTellsWhatBecameOfEachCounterexample(t *testing.T) {
	examples := func(states ...string) []result.Counterexample {
		out := make([]result.Counterexample, 0, len(states))
		for i, s := range states {
			out = append(out, result.Counterexample{Order: string(rune('a' + i)), State: s})
		}
		return out
	}
	for _, c := range []struct {
		check *result.FormalCheck
		want  []string
	}{
		{&result.FormalCheck{Verdict: "checked"}, []string{"反例は見つかりませんでした。"}},
		{&result.FormalCheck{Verdict: "checked", Method: "lean"}, []string{"起きうる順番は調べていません。"}},
		{&result.FormalCheck{Verdict: "checked", Method: "both"}, []string{"起きうる順番と判定の性質を"}},
		{&result.FormalCheck{Verdict: "checked", Counterexamples: examples("fixed")}, []string{"反例は 1 件で、実装の前に設計を直しました。"}},
		{&result.FormalCheck{Verdict: "checked", Counterexamples: examples("fixed", "accepted")},
			[]string{"反例は 2 件で、実装の前に設計を直したのは 1 件、人が残すと決めたのは 1 件です。", "- 反例: b（人が残すと決めた）"}},
		{&result.FormalCheck{Verdict: "skipped", Skip: "time_limit", Counterexamples: examples("fixed")},
			[]string{"時間の上限に達しました。順番の穴は、機械では調べ切れていません。", "- 反例: a（直した設計の調べ直しは終わっていない）"}},
		{&result.FormalCheck{Verdict: "skipped", Skip: "no_plugin"}, []string{"proofsniff が使えません。"}},
		{&result.FormalCheck{Verdict: "skipped", Skip: "collision"}, []string{"ほかの重い検査とぶつかりました。"}},
		{&result.FormalCheck{Verdict: "skipped", Skip: "denied"}, []string{"操作が断られました。"}},
	} {
		got := formalNoteBody(t, message.Japanese, c.check)
		for _, want := range c.want {
			if !strings.Contains(got, want) {
				t.Errorf("%q が本文に無い:\n%s", want, got)
			}
		}
	}
}
