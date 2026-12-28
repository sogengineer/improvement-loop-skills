//declscope:core

package checkplan

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func TestMissingRowsNameFilesOfGroupsWithoutARowAndFailTheImpactCheck(t *testing.T) {
	tb := miniTable()
	missing := missingRows(tb, []string{"docs/a.md", "stray.bin", "misc/x"}, nil, nil)
	if want := [][2]string{{"stray.bin", unmatched}, {"misc/x", "BALL"}}; !slices.Equal(missing, want) {
		t.Fatalf("%v", missing)
	}
	wt := newFakeWorktree()
	wt.changed = []string{"docs/a.md", "stray.bin", "misc/x"}
	var out bytes.Buffer
	if code := verifyImpact(wt, tb, "main", &out); code != 1 {
		t.Fatalf("%d", code)
	}
	for _, part := range []string{"2 件ある", "- stray.bin（UNMATCHED どの組にも当たらない）", "- misc/x（BALL 受け皿）", "直し方:"} {
		if !strings.Contains(out.String(), part) {
			t.Fatalf("%q が無い: %s", part, out.String())
		}
	}
}

func TestMissingRowsTreatAVersionOnlyFixtureByWhetherItIsVersionOnly(t *testing.T) {
	tb := miniTable()
	plain := missingRows(tb, []string{"fx/a.json"}, nil, nil)
	versionOnly := missingRows(tb, []string{"fx/a.json"}, map[string]bool{"fx/a.json": true}, nil)
	if len(plain) != 1 || len(versionOnly) != 0 {
		t.Fatalf("見本の版の行だけの差のときだけ FX の行に当たる: %v / %v", plain, versionOnly)
	}
}

func TestVerifyImpactFailsOnAMissingRowAndPassesOtherwise(t *testing.T) {
	wt := newFakeWorktree()
	var out bytes.Buffer
	wt.changed = []string{"docs/a.md"}
	if code := verifyImpact(wt, miniTable(), "main", &out); code != 0 || !strings.Contains(out.String(), "1 ファイルは、どれも表に行がある") {
		t.Fatalf("%d %s", code, out.String())
	}
	out.Reset()
	wt.changed = []string{"docs/a.md", "stray.bin"}
	if code := verifyImpact(wt, miniTable(), "main", &out); code != 1 || !strings.Contains(out.String(), "stray.bin") {
		t.Fatalf("%d %s", code, out.String())
	}
	out.Reset()
	wt.hasBase = false
	if code := verifyImpact(wt, miniTable(), "main", &out); code != 1 || !strings.Contains(out.String(), "merge-base を取れない（base=main）") {
		t.Fatalf("%d %s", code, out.String())
	}
}

func TestHeavyCriteriaAreDerivedFromTheTable(t *testing.T) {
	if got := formatHeavy(miniTable()); !strings.Contains(got, "| X 検査X | 5 | DOC 文書、SRC ソース、BALL 受け皿 | - | - |") {
		t.Fatalf("%s", got)
	}
}

func TestAFileWithoutARowIsAlwaysNamedAndFailsTheImpactCheckUnlessItWasDeleted(t *testing.T) {
	tb := miniTable()
	rapid.Check(t, func(r *rapid.T) {
		files := rapid.SliceOfNDistinct(fileNames(), 0, 6, func(s string) string { return s }).Draw(r, "files")
		deleted := map[string]bool{}
		var gone []string
		for _, f := range files {
			if rapid.Bool().Draw(r, "deleted "+f) {
				deleted[f], gone = true, append(gone, f)
			}
		}
		wt := newFakeWorktree()
		wt.changed = files
		wt.deleted = gone
		var out bytes.Buffer
		code := verifyImpact(wt, tb, "main", &out)
		var want []string
		named := make([]string, 0, len(files))
		for _, f := range files {
			if g := tb.groupOf(f, nil); !deleted[f] && (g == unmatched || g == "BALL") {
				want = append(want, f)
			}
		}
		for _, m := range missingRows(tb, files, nil, deleted) {
			named = append(named, m[0])
		}
		if !slices.Equal(want, named) || (code == 1) != (len(want) > 0) {
			r.Fatalf("名指し %v・期待 %v・終了コード %d", named, want, code)
		}
	})
}

func TestFormatTimesListsChecksRunsAndPlaces(t *testing.T) {
	lines := []string{
		`{"started":"2026-12-19T10:00:00+09:00","root":"/w/theme-a","stage":"pr","exit_code":0,"checks":[{"check":"X","result":"ran","seconds":420},{"check":"Y","result":"reused","seconds":0},{"check":"Z","result":"failed","seconds":30}]}`,
		`{"started":"2026-12-19T11:00:00+09:00","root":"/w/theme-b/","stage":"check","exit_code":0,"checks":[{"check":"Y","result":"partly","seconds":60}]}`,
		`not json`,
	}
	runs, broken := parseRuns(lines)
	text := formatTimes(runs, miniTable(), broken)
	for _, part := range []string{
		"- 記録 2 回・読めない行 1。目標: 速い検査の1回 5分・重い検査に当たらないテーマ 12分・当たるテーマ 40分",
		"| X | 重い | 1 | 7.0 | 7.0 | 5 |",
		"| Y | 速い | 1 | 1.0 | 1.0 | - |",
		"- X: 中央値 7.0分が目標 5分を超える",
		"| 2026-12-19T10:00 | theme-a | pr | 0.5 | 7.0 | 0 |",
		"| theme-b | 1 | 1.0 | 当たらない | 12 | 内 |",
	} {
		if !strings.Contains(text, part) {
			t.Fatalf("%q が無い:\n%s", part, text)
		}
	}
	if empty := formatTimes(nil, miniTable(), 0); !strings.Contains(empty, "- 無し") || !strings.Contains(empty, "記録 0 回") {
		t.Fatalf("%s", empty)
	}
}

func book(maxEntries, days int, entries ...quarantineEntry) []byte {
	out, err := json.Marshal(map[string]any{"limits": map[string]int{"max_entries": maxEntries, "max_days": days}, "entries": append([]quarantineEntry{}, entries...)})
	if err != nil {
		panic(err)
	}
	return out
}

func quarantined(test, since string) quarantineEntry {
	return quarantineEntry{Check: "U1", Test: test, Since: since, Request: "直す"}
}

func quarantineCount(raw []byte) int {
	var b quarantineBook
	if json.Unmarshal(raw, &b) != nil {
		return 0
	}
	return len(b.Entries)
}

func TestQuarantineProblems(t *testing.T) {
	today := "2026-12-19"
	cases := map[string]struct {
		raw  []byte
		want string
	}{
		"空は通る":      {book(5, 14), ""},
		"件数の上限超え":   {book(1, 14, quarantined("a", today), quarantined("b", today)), "隔離が 2 件で、上限 1 件を超える"},
		"期間を過ぎた":    {book(5, 14, quarantined("a", "2026-12-01")), "隔離から 18 日で、上限 14 日を過ぎた"},
		"未来の日付":     {book(5, 14, quarantined("a", "2027-01-01")), "隔離した日 2027-01-01 が読めないか、今日より後"},
		"同じテスト":     {book(5, 14, quarantined("a", today), quarantined("a", today)), "a: 同じテストが 2 件ある"},
		"形が読めない":    {[]byte(`[]`), "隔離の記録の形が読めない"},
		"上限が読めない":   {[]byte(`{"entries":[]}`), "隔離の上限（limits の max_entries・max_days）が読めない"},
		"記載の欄が足りない": {[]byte(`{"limits":{"max_entries":5,"max_days":14},"entries":[{"check":"U1"}]}`), "1 件目の形が読めない"},
		"日付でない":     {book(5, 14, quarantined("a", "2026-02-30")), "隔離した日 2026-02-30 が読めないか"},
	}
	for name, c := range cases {
		got := strings.Join(quarantineProblems(c.raw, today), "／")
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Fatalf("%s: %q（期待 %q）", name, got, c.want)
		}
	}
}

func TestQuarantineAddRefusesWhenItWouldExceedTheLimits(t *testing.T) {
	today := "2026-12-19"
	raw := book(1, 14, quarantined("a", today))
	if out, note, ok := quarantineAdd(raw, quarantined("b", today), today); ok || out != nil || !strings.Contains(note, "上限 1 件を超える") {
		t.Fatalf("上限を超える追加は断る: %v %s", ok, note)
	}
	if out, note, ok := quarantineAdd(raw, quarantined("a", today), today); !ok || out != nil || !strings.Contains(note, "隔離中") {
		t.Fatalf("同じテストは足さずに通す: %v %s", ok, note)
	}
	out, note, ok := quarantineAdd(book(2, 14, quarantined("a", today)), quarantined("b", today), today)
	if !ok || out == nil || !strings.Contains(note, "b を隔離した") || quarantineCount(out) != 2 {
		t.Fatalf("上限の内なら足す: %v %s", ok, note)
	}
}

func TestQuarantineNeverPassesOrGrowsBeyondItsLimits(t *testing.T) {
	today := "2026-12-19"
	days := []string{"2026-12-19", "2026-12-10", "2026-12-01", "2026-11-01", "2027-01-01"}
	rapid.Check(t, func(r *rapid.T) {
		maxEntries := rapid.IntRange(0, 4).Draw(r, "max")
		maxDays := rapid.IntRange(0, 20).Draw(r, "days")
		n := rapid.IntRange(0, 5).Draw(r, "n")
		var entries []quarantineEntry
		for i := 0; i < n; i++ {
			entries = append(entries, quarantined(fmt.Sprintf("t%d", rapid.IntRange(0, 6).Draw(r, "name")), rapid.SampledFrom(days).Draw(r, "since")))
		}
		raw := book(maxEntries, maxDays, entries...)
		clean := len(quarantineProblems(raw, today)) == 0
		out, _, ok := quarantineAdd(raw, quarantined("new", today), today)
		if !clean && (ok || out != nil) {
			r.Fatalf("今の記録が通らないのに足した")
		}
		if out != nil && len(quarantineProblems(out, today)) != 0 {
			r.Fatalf("足した後の記録が通らない")
		}
		if out != nil && quarantineCount(out) > maxEntries {
			r.Fatalf("上限を超えて足した")
		}
	})
}

func TestSameTreeFailuresFindAFailThenPassOnTheSameTree(t *testing.T) {
	lines := []string{
		`{"started":"2026-12-19T10:00:00+09:00","trees":{"work":"abcdef1234567","index":"i","head":"h"},"checks":[{"check":"U1","result":"failed","seconds":1}]}`,
		`{"started":"2026-12-19T10:05:00+09:00","trees":{"work":"abcdef1234567","index":"i","head":"h"},"checks":[{"check":"U1","result":"ran","seconds":1}]}`,
		`{"started":"2026-12-19T10:06:00+09:00","trees":{"work":"zzz","index":"i","head":"h"},"checks":[{"check":"U1","result":"ran","seconds":1}]}`,
		`壊れた行`,
	}
	runs, broken := parseRuns(lines)
	if broken != 1 || len(runs) != 3 {
		t.Fatalf("%d %d", broken, len(runs))
	}
	if text := sameTreeFailures(runs); text != "- U1: 同じ木（abcdef123）で 2026-12-19T10:00:00+09:00 に落ち、2026-12-19T10:05:00+09:00 に通った" {
		t.Fatalf("%s", text)
	}
	if sameTreeFailures(nil) != "同じ木で落ちて通った検査は無い" {
		t.Fatal("無いときの文")
	}
}
