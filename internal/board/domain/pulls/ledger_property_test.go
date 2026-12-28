//declscope:core

package pulls

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestLedgerPBrd02(t *testing.T) {
	t.Log("P-BRD-02")
	rapid.Check(t, func(t *rapid.T) {
		heads := rapid.SampledFrom([]string{"", "a", "b", "c"})
		patches := rapid.SampledFrom([]string{"", "p", "q"})
		mark := rapid.Custom(func(t *rapid.T) Mark {
			return NewMark(domain.Instant(rapid.IntRange(0, 9).Draw(t, "at")),
				rapid.SampledFrom([]string{"o/r", "o/s"}).Draw(t, "repo"),
				rapid.IntRange(1, 2).Draw(t, "number"),
				rapid.SampledFrom([]Kind{KindApprove, KindWithdraw, "other"}).Draw(t, "kind"),
				heads.Draw(t, "head"), patches.Draw(t, "patch"))
		})
		marks := rapid.SliceOfN(mark, 0, 8).Draw(t, "marks")
		head, current := heads.Draw(t, "now head"), patches.Draw(t, "now patch")

		var last *Mark
		for i := len(marks) - 1; i >= 0 && last == nil; i-- {
			m := marks[i]
			if m.repo == "o/r" && m.number == 1 && (m.kind == KindApprove || m.kind == KindWithdraw) {
				last = &m
			}
		}
		approval, found := Approved(marks, "o/r", 1)
		if want := last != nil && last.kind == KindApprove; found != want {
			t.Fatalf("Approve があるか: %v（%v のはず）", found, want)
		}
		if !found {
			return
		}
		asked := false
		covers := approval.Covers(head, func() string { asked = true; return current })
		want := head != "" && (head == last.head || last.patch != "" && current == last.patch)
		if covers != want {
			t.Fatalf("Approve が効くか: %v（%v のはず）", covers, want)
		}
		if asked && head == last.head {
			t.Fatal("先頭が同じなのに指紋を取った")
		}
	})
}

// WHY: 取り消しで終わる並びと空の指紋どうしは乱数ではまれにしか引かれないので、短い並びを全部通す
func TestLedgerPBrd05(t *testing.T) {
	t.Log("P-BRD-05")
	kinds, heads, patches := []Kind{KindApprove, KindWithdraw, "other"}, []string{"a", "b"}, []string{"", "p"}
	const each = 3 * 2 * 2
	for size, total := 0, 1; size <= 3; size, total = size+1, total*each {
		for code := 0; code < total*2*2; code++ {
			head, patch, rest := heads[code%2], patches[code/2%2], code/4
			var marks []Mark
			var last Mark
			for ; len(marks) < size; rest /= each {
				one := NewMark(1, "o/r", 1, kinds[rest%3], heads[rest/3%2], patches[rest/6%2])
				marks = append(marks, one)
				if one.kind != "other" {
					last = one
				}
			}
			approval, found := Approved(marks, "o/r", 1)
			covers := found && approval.Covers(head, func() string { return patch })
			want := last.kind == KindApprove && (last.head == head || last.patch != "" && last.patch == patch)
			if covers != want {
				t.Fatalf("%+v の後の %s（指紋 %q）に Approve が効くか: %v（%v のはず）", marks, head, patch, covers, want)
			}
		}
	}
}

func TestLedgerPBrd04(t *testing.T) {
	t.Log("P-BRD-04")
	bases, heads, patches := []string{"", "main", "other"}, []string{"a", "b"}, []string{"", "p", "q"}
	for code := 0; code < 3*3*2*2*3*3; code++ {
		rest := code
		pick := func(from []string) string {
			got := from[rest%len(from)]
			rest /= len(from)
			return got
		}
		base, now := pick(bases), pick(bases)
		head, nowHead := pick(heads), pick(heads)
		patch, nowPatch := pick(patches), pick(patches)

		approval, _ := Approved([]Mark{NewMark(1, "o/r", 1, KindApprove, head, patch).Into(base)}, "o/r", 1)
		covers := approval.For(now).Covers(nowHead, func() string { return nowPatch })
		want := base != "" && base == now && head == nowHead || patch != "" && patch == nowPatch
		if covers != want {
			t.Fatalf("%q の %s（指紋 %q）への Approve が、%q の %s（指紋 %q）に効くか: %v（%v のはず）",
				base, head, patch, now, nowHead, nowPatch, covers, want)
		}
	}
}
