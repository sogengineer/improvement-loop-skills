//declscope:core

package ledger

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

type scriptRunner struct {
	guardCalls int
	baseline   string
	kills      func(g *guard, m Record) string
}

func (s *scriptRunner) Resolve(id string) (*guard, string) {
	s.guardCalls++
	form := "property"
	if strings.HasPrefix(id, "ex") {
		form = "example"
	}
	return &guard{id: id, form: form}, ""
}

func (s *scriptRunner) Baseline(*guard) string {
	s.guardCalls++
	return s.baseline
}

func (s *scriptRunner) Kills(g *guard, m Record) string {
	s.guardCalls++
	if s.kills == nil {
		return ""
	}
	return s.kills(g, m)
}

func (s *scriptRunner) Unloadable(path string) string {
	if strings.HasPrefix(path, "docs/") {
		return "写しに入らない"
	}
	return ""
}

func ledgerKinds(kinds []string, entries ...Record) Ledger {
	l := Ledger{kinds: map[string]Record{}, checks: map[string]Record{}, present: true, entries: entries}
	for _, k := range kinds {
		l.kinds[k] = Record{"id": k, "name": "n", "definition": "d"}
		l.kindOrder = append(l.kindOrder, k)
	}
	return l
}

func withPrefix(problems []string, prefix string) bool {
	return len(problems) > 0 && !slices.ContainsFunc(problems, func(p string) bool { return !strings.HasPrefix(p, prefix) })
}

func TestSecondOfAKindFailsUnlessAKindWideGuardOfAKindFormKillsEveryRevertOfTheKind(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		form := rapid.SampledFrom([]string{"P-X-02", "L-X-02", "I-X-02", "ex-X-02"}).Draw(r, "guard")
		scope := rapid.SampledFrom([]string{"site", "kind"}).Draw(r, "scope")
		killsPeer := rapid.Bool().Draw(r, "killsPeer")
		peer := entry("F-A-01", "k", []any{guardRef("P-X-01", "site")}, "a")
		second := entry("F-A-02", "k", []any{guardRef(form, scope)}, "b")
		run := &scriptRunner{kills: func(g *guard, m Record) string {
			if g.id == form && strings.HasSuffix(pyText(m["find"]), "a") && !killsPeer {
				return "生き残った"
			}
			return ""
		}}
		got := judge(ledgerKinds([]string{"k"}, peer), ledgerKinds([]string{"k"}, peer, second), nil, false, run, nil)
		wantPass := scope == "kind" && !strings.HasPrefix(form, "ex") && killsPeer
		if failed := slices.ContainsFunc(got, func(p string) bool { return strings.HasPrefix(p, "FL5") }); failed == wantPass {
			r.Fatalf("%s・%s・種類の全変異を落とす=%v: 合格=%v のはず（%v）", form, scope, killsPeer, wantPass, got)
		}
	})
}

func TestClaimedIdsAndAddedIdsMustMatchOtherwiseOnlyFL3FailsWithoutRunningAnyGuard(t *testing.T) {
	ids := []string{"F-A-01", "F-A-02", "F-A-03", "F-A-04"}
	rapid.Check(t, func(r *rapid.T) {
		var claimed, added []string
		claimed = rapid.SliceOfNDistinct(rapid.SampledFrom(ids), 0, 4, func(s string) string { return s }).Draw(r, "claimed")
		added = rapid.SliceOfNDistinct(rapid.SampledFrom(ids), 0, 4, func(s string) string { return s }).Draw(r, "added")
		entries, kinds := make([]Record, 0, len(added)), make([]string, 0, len(added))
		for i, id := range added {
			kind := fmt.Sprintf("k%d", i)
			kinds = append(kinds, kind)
			entries = append(entries, entry(id, kind, []any{guardRef("P-X-01", "site")}, "a"))
		}
		run := &scriptRunner{}
		got := judge(ledgerKinds(nil), ledgerKinds(kinds, entries...), claimed, true, run, nil)
		diff := 0
		for _, id := range ids {
			if slices.Contains(claimed, id) != slices.Contains(added, id) {
				diff++
			}
		}
		if diff == 0 {
			if len(got) != 0 {
				r.Fatalf("一致するのに落ちた: %v", got)
			}
			return
		}
		if len(got) != diff || !withPrefix(got, "FL3") || run.guardCalls != 0 {
			r.Fatalf("違う id %d 個が FL3 だけで出て守りを回さないはず: %v（守りを回した %d 回）", diff, got, run.guardCalls)
		}
	})
}

func TestABrokenOrWeakenedLedgerFailsBeforeAnyGuardRuns(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		breakage := rapid.SampledFrom([]string{"none", "base-unreadable", "head-unreadable", "unknown-kind", "extra-field", "duplicate-id", "kind-lost", "entry-lost", "entry-changed"}).Draw(r, "breakage")
		old := entry("F-A-00", "k", []any{guardRef("P-X-00", "kind")}, "z")
		added := entry("F-A-01", "k", []any{guardRef("P-X-01", "kind")}, "a")
		base, head := ledgerKinds([]string{"k"}, old), ledgerKinds([]string{"k"}, old, added)
		prefix := "FL1"
		switch breakage {
		case "base-unreadable":
			base.problems, prefix = []string{"読めない"}, "FL0"
		case "head-unreadable":
			head.problems = []string{"読めない"}
		case "unknown-kind":
			added["kind"] = "nowhere"
		case "extra-field":
			added["extra"] = "x"
		case "duplicate-id":
			added["id"] = "F-A-00"
		case "kind-lost":
			delete(head.kinds, "k")
			head.kindOrder, prefix = nil, "FL2"
		case "entry-lost":
			head.entries, prefix = []Record{added}, "FL2"
		case "entry-changed":
			head.entries[0] = entry("F-A-00", "k", []any{guardRef("P-X-00", "kind")}, "z")
			head.entries[0]["summary"], prefix = "別の文", "FL2"
		}
		run := &scriptRunner{}
		got := judge(base, head, nil, false, run, nil)
		if breakage == "none" {
			if len(got) != 0 {
				r.Fatalf("壊れていないのに落ちた: %v", got)
			}
			return
		}
		if !slices.ContainsFunc(got, func(p string) bool { return strings.HasPrefix(p, prefix) }) || run.guardCalls != 0 {
			r.Fatalf("%s: %s が出て守りを回さないはず: %v（守りを回した %d 回）", breakage, prefix, got, run.guardCalls)
		}
	})
}

func TestMovingTheRevertOfAnEntryOfBaseRerunsItsGuardAgainstTheNewMutants(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		moved := rapid.Bool().Draw(r, "moved")
		survives := rapid.Bool().Draw(r, "survives")
		brokenBaseline := rapid.Bool().Draw(r, "brokenBaseline")
		old := entry("F-A-01", "k", []any{guardRef("P-X-01", "site")}, "a")
		now := entry("F-A-01", "k", []any{guardRef("P-X-01", "site")}, "a")
		if moved {
			now = entry("F-A-01", "k", []any{guardRef("P-X-01", "site")}, "moved")
		}
		run := &scriptRunner{kills: func(_ *guard, m Record) string {
			if survives && strings.HasSuffix(pyText(m["find"]), "moved") {
				return "生き残った"
			}
			return ""
		}}
		if brokenBaseline {
			run.baseline = "通らない"
		}
		got := judge(ledgerKinds([]string{"k"}, old), ledgerKinds([]string{"k"}, now), nil, false, run, nil)
		switch {
		case !moved:
			if len(got) != 0 || run.guardCalls != 0 {
				r.Fatalf("動かしていないのに守りを回した・落ちた: %v（%d 回）", got, run.guardCalls)
			}
		case brokenBaseline || survives:
			if len(got) != 1 || !strings.HasPrefix(got[0], "FL4 項目 F-A-01（base から動かした revert）") {
				r.Fatalf("動かした revert を落とさない守りは FL4: %v", got)
			}
		default:
			if len(got) != 0 {
				r.Fatalf("動かした revert を守りが落とすなら合格: %v", got)
			}
		}
	})
}

func TestARevertFailsWhenItMissesTheLocationHitsATestOrAGateOrCopiesAnotherEntry(t *testing.T) {
	files := []string{"src/a.go", "src/other.go", "tests/test_a.py", "src/a_test.go", "tools/findings-ledger/entries/x.json", "tools/property-ledger/a.json", "internal/devtools/ledger/x.go", "tools/property_ledger.py", "src/test_b.py", "tests/helper.py"}
	rapid.Check(t, func(r *rapid.T) {
		file := rapid.SampledFrom(files).Draw(r, "file")
		listed := rapid.Bool().Draw(r, "listed")
		copied := rapid.Bool().Draw(r, "copied")
		peer := entry("F-A-01", "k", []any{guardRef("P-X-01", "site")}, "a")
		find := "b"
		if copied {
			find = "a"
		}
		second := entry("F-A-02", "k", []any{guardRef("P-X-02", "kind")}, find)
		if file != "src/a.go" {
			second["revert"] = append(second["revert"].([]any), Record{"file": file, "find": "c", "replace": "x"})
			if listed {
				second["location"] = []any{"src/a.go:3", file}
			}
		}
		got := judge(ledgerKinds([]string{"k"}, peer), ledgerKinds([]string{"k"}, peer, second), nil, false, &scriptRunner{}, nil)
		testLike := strings.HasPrefix(file, "tests/") || strings.HasSuffix(file, "_test.go") || strings.HasPrefix(file, "tools/") || strings.HasPrefix(file, "internal/") ||
			strings.HasPrefix(path.Base(file), "test_") || path.Base(file) == "property_ledger.py"
		switch {
		case file != "src/a.go" && (!listed || testLike):
			if !withPrefix(got, "FL1") {
				r.Fatalf("%s（location に挙げた=%v）: FL1 だけが出るはず: %v", file, listed, got)
			}
		case copied:
			if len(got) != 1 || !strings.HasPrefix(got[0], "FL5 項目 F-A-02: revert の変異1が、同じ種類の F-A-01 の変異と同じ") {
				r.Fatalf("他の項目の写しは FL5: %v", got)
			}
		default:
			if len(got) != 0 {
				r.Fatalf("%s: 合格のはず: %v", file, got)
			}
		}
	})
}

func TestAnEntryWhoseLocationCannotCarryAGuardFailsWithFL7AndItsGuardsAreNeverRun(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		place := rapid.SampledFrom([]string{"docs/a.md", "docs/x/b.md", "src/a.go"}).Draw(r, "place")
		line := rapid.SampledFrom([]string{"", ":3", ":3-9"}).Draw(r, "line")
		e := entry("F-A-01", "k", []any{guardRef("P-X-01", "site")}, "a")
		e["location"] = []any{place + line}
		e["revert"].([]any)[0].(Record)["file"] = place
		run := &scriptRunner{}
		got := judge(ledgerKinds([]string{"k"}), ledgerKinds([]string{"k"}, e), nil, false, run, nil)
		if strings.HasPrefix(place, "docs/") {
			if len(got) != 1 || !strings.HasPrefix(got[0], "FL7 項目 F-A-01") || run.guardCalls != 0 {
				r.Fatalf("%s%s: FL7 だけで守りを回さないはず: %v（%d 回）", place, line, got, run.guardCalls)
			}
			return
		}
		if len(got) != 0 || run.guardCalls == 0 {
			r.Fatalf("%s%s: 守りを回して合格のはず: %v（%d 回）", place, line, got, run.guardCalls)
		}
	})
}
