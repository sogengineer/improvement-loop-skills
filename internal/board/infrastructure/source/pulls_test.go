//declscope:core

package source

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type fakeGitHub struct {
	t             *testing.T
	calls, answer string
}

// WHY: 本物の gh は無い番号があると出力を出して終了コード1で終わるので、偽物もそうする
func newFakeGitHub(t *testing.T) fakeGitHub {
	t.Helper()
	dir := t.TempDir()
	f := fakeGitHub{t: t, calls: filepath.Join(dir, "calls"), answer: filepath.Join(dir, "answer")}
	isolate(t, `echo "$@" >> "`+f.calls+`"; cat "`+f.answer+`"; exit 1`)
	return f
}

func (f fakeGitHub) asked() []string {
	raw, _ := os.ReadFile(f.calls) // WHY: 無ければ0回
	return strings.Split(strings.TrimSpace(string(raw)), "\n")[:strings.Count(string(raw), "\n")]
}

func (f fakeGitHub) say(nodes ...string) {
	write(f.t, f.answer, `{"data":{"repository":{`+strings.Join(nodes, ",")+`}},"errors":[{"type":"NOT_FOUND"}]}`)
}

func node(number, state, mergeable, rollup, extra string) string {
	return `"p` + number + `":{"number":` + number + `,"url":"https://github.com/owner/name/pull/` + number + `","state":"` + state +
		`","isDraft":false,"mergeable":"` + mergeable + `","headRefOid":"abc","baseRefName":"main","isMergeQueueEnabled":false,"changedFiles":3,"createdAt":"2026-01-02T03:04:05Z",` +
		extra + `"commits":{"nodes":[{"commit":{"statusCheckRollup":` + rollup + `}}]}}`
}

func openNode(number string) string {
	return node(number, "OPEN", "MERGEABLE", "null", "")
}

func numbersOf(found []boardview.Pull) []int {
	out := make([]int, 0, len(found))
	for _, p := range found {
		out = append(out, p.Number)
	}
	return out
}

func TestEveryGitHubValueIsTurnedIntoTheBoardValue(t *testing.T) {
	gh := newFakeGitHub(t)
	rollup := func(state string) string { return `{"state":"` + state + `"}` }
	gh.say(
		node("1", "OPEN", "MERGEABLE", "null", `"mergedAt":null,"closedAt":null,`),
		node("2", "OPEN", "CONFLICTING", rollup("SUCCESS"), ""),
		node("3", "OPEN", "UNKNOWN", rollup("FAILURE"), ""),
		node("4", "OPEN", "MERGEABLE", rollup("ERROR"), ""),
		node("5", "OPEN", "MERGEABLE", rollup("PENDING"), ""),
		node("6", "MERGED", "UNKNOWN", rollup("EXPECTED"), `"mergedAt":"2026-01-03T00:00:00Z","closedAt":"2026-01-04T00:00:00Z",`),
		node("7", "CLOSED", "CONFLICTING", "null", `"mergedAt":null,"closedAt":"2026-01-04T00:00:00Z",`),
	)
	found, ok := (&GitHub{}).Pulls("owner/name", []int{1, 2, 3, 4, 5, 6, 7})
	if !ok || len(found) != 7 {
		t.Fatalf("%v %+v", ok, found)
	}
	got := make([]string, 0, len(found))
	for _, p := range found {
		got = append(got, p.State+" "+p.Conflict+" "+p.Checks)
	}
	want := []string{"open none none", "open found passed", "open unknown failed", "open none failed", "open none running",
		"merged none running", "closed none none"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("値 %v", got)
	}
	opened := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC).UnixMilli()
	first := boardview.Pull{Repo: "owner/name", Number: 1, URL: "https://github.com/owner/name/pull/1", State: "open", Conflict: "none",
		Checks: "none", Head: "abc", Base: "main", Files: 3, OpenedAt: opened}
	if found[0] != first {
		t.Fatalf("欄 %+v", found[0])
	}
	day := func(n int) int64 { return time.Date(2026, 1, n, 0, 0, 0, 0, time.UTC).UnixMilli() }
	if *found[5].EndedAt != day(3) || *found[6].EndedAt != day(4) {
		t.Fatalf("終わった時刻 %d %d", *found[5].EndedAt, *found[6].EndedAt)
	}
	calls := gh.asked()
	if len(calls) != 1 || !strings.Contains(calls[0], "p1:pullRequest(number:1){...f} p2:pullRequest(number:2){...f}") {
		t.Fatalf("1回に番号を並べる: %q", calls)
	}
	for _, field := range []string{"title", "body", "contexts"} {
		if strings.Contains(calls[0], field) {
			t.Errorf("一覧は %s を聞かない: %s", field, calls[0])
		}
	}
	if !strings.HasSuffix(calls[0], "-f owner=owner -f name=name") {
		t.Errorf("持ち主と名前: %s", calls[0])
	}
}

func TestDetailsHaveTheTextAndTheStateOfEveryCheck(t *testing.T) {
	gh := newFakeGitHub(t)
	run := func(name, status, conclusion string) string {
		return `{"__typename":"CheckRun","name":"` + name + `","status":"` + status + `","conclusion":"` + conclusion + `"}`
	}
	status := func(name, state string) string {
		return `{"__typename":"StatusContext","context":"` + name + `","state":"` + state + `"}`
	}
	contexts := []string{run("a", "IN_PROGRESS", ""), run("b", "COMPLETED", "SUCCESS"), run("c", "COMPLETED", "NEUTRAL"),
		run("d", "COMPLETED", "SKIPPED"), run("e", "COMPLETED", "FAILURE"), run("f", "COMPLETED", "CANCELLED"),
		status("g", "SUCCESS"), status("h", "PENDING"), status("i", "EXPECTED"), status("j", "FAILURE"), status("k", "ERROR")}
	gh.say(node("1", "OPEN", "MERGEABLE", `{"state":"FAILURE","contexts":{"nodes":[`+strings.Join(contexts, ",")+`]}}`,
		`"title":"題","body":"本文","additions":5,"deletions":2,`))
	found, ok := (&GitHub{}).Details("owner/name", []int{1})
	if !ok || len(found) != 1 || found[0].Title != "題" || found[0].Body != "本文" || found[0].Additions != 5 || found[0].Deletions != 2 {
		t.Fatalf("%v %+v", ok, found)
	}
	got := make([]string, 0, len(found[0].Runs))
	for _, r := range found[0].Runs {
		got = append(got, r.Name+" "+r.State)
	}
	want := []string{"a running", "b passed", "c passed", "d passed", "e failed", "f failed", "g passed", "h running", "i running", "j failed", "k failed"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("検査 %v", got)
	}
	if calls := gh.asked(); !strings.Contains(calls[0], "contexts(first:100)") || !strings.Contains(calls[0], "title body") {
		t.Fatalf("詳しい中身の問い合わせ: %q", calls)
	}
}

func TestAMergedPullIsKeptAndTheOthersAreReusedForTenSeconds(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.say(openNode("1"), node("2", "MERGED", "UNKNOWN", "null", ""), openNode("3"))
	g := &GitHub{}
	ask := func(count int, numbers ...int) {
		t.Helper()
		found, ok := g.Pulls("owner/name", numbers)
		if !ok || !reflect.DeepEqual(numbersOf(found), numbers) || len(gh.asked()) != count {
			t.Fatalf("%v %v・%d 回（%d 回のはず）", ok, numbersOf(found), len(gh.asked()), count)
		}
	}
	pass := func(span domain.Span) {
		for _, e := range g.repos["owner/name"].list {
			e.until -= domain.Instant(span)
		}
	}
	ask(1, 1, 2)
	ask(1, 1, 2)
	pass(9 * domain.Minute / 60)
	ask(1, 1, 2)
	pass(domain.Minute / 60)
	ask(2, 1, 2)
	if last := gh.asked()[1]; strings.Contains(last, "number:2") || !strings.Contains(last, "number:1") {
		t.Fatalf("merged は聞き直さない: %s", last)
	}
	ask(3, 1, 2, 3)
	ask(3, 2)
	pass(domain.Minute)
	ask(3, 2)
}

func TestAPullThatIsMissingOrIncompleteIsTheOnlyOneLeftOut(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.say(openNode("1"), `"p2":null`, strings.Replace(openNode("3"), `"headRefOid":"abc",`, "", 1), openNode("4"),
		strings.Replace(openNode("5"), `"baseRefName":"main",`, "", 1), strings.Replace(openNode("6"), `"main"`, `""`, 1),
		strings.Replace(openNode("7"), `"isMergeQueueEnabled":false,`, "", 1), strings.Replace(openNode("8"), "Enabled\":false", "Enabled\":true", 1))
	found, ok := (&GitHub{}).Pulls("owner/name", []int{1, 2, 3, 4, 5, 6, 7, 8})
	if ok || !reflect.DeepEqual(numbersOf(found), []int{1, 4, 8}) || found[1].Queue || !found[2].Queue {
		t.Fatalf("%v %+v", ok, found)
	}
	details, ok := (&GitHub{}).Details("owner/name", []int{1})
	if ok || len(details) != 0 {
		t.Fatalf("題の欄が無い: %v %+v", ok, details)
	}
}

const detailFieldsOfFake = `"title":"題","body":"本文","additions":5,"deletions":2,`

func bothRead(t *testing.T, g *GitHub, ok bool, numbers ...int) {
	t.Helper()
	list, listOK := g.Pulls("owner/name", numbers)
	details, detailsOK := g.Details("owner/name", numbers)
	if listOK != ok || detailsOK != ok || len(list) != len(numbers) || len(details) != len(numbers) {
		t.Fatalf("%v %v %+v %+v", listOK, detailsOK, list, details)
	}
}

func TestAnOpenPullKeptFromAnEarlierReadIsNotShownAsFreeOfConflictWhileGitHubIsDown(t *testing.T) {
	gh := newFakeGitHub(t)
	say := func() {
		gh.say(node("1", "OPEN", "MERGEABLE", "null", detailFieldsOfFake),
			node("2", "OPEN", "CONFLICTING", "null", detailFieldsOfFake),
			node("3", "MERGED", "UNKNOWN", "null", detailFieldsOfFake),
			node("4", "CLOSED", "MERGEABLE", "null", detailFieldsOfFake))
	}
	g := &GitHub{}
	seen := func(ok bool, want ...string) {
		t.Helper()
		bothRead(t, g, ok, 1, 2, 3, 4)
		list, _ := g.Pulls("owner/name", []int{1, 2, 3, 4})
		details, _ := g.Details("owner/name", []int{1, 2, 3, 4})
		for i := range want {
			if list[i].Conflict != want[i] || details[i].Conflict != want[i] {
				t.Fatalf("%d: %s %s（%s のはず）", list[i].Number, list[i].Conflict, details[i].Conflict, want[i])
			}
		}
	}
	expire := func() {
		for _, e := range g.repos["owner/name"].list {
			e.until -= domain.Instant(domain.Minute)
		}
		for _, e := range g.repos["owner/name"].details {
			e.until -= domain.Instant(domain.Minute)
		}
	}
	say()
	seen(true, "none", "found", "none", "none")
	write(t, gh.answer, "not json")
	expire()
	seen(false, "unknown", "found", "none", "none")
	say()
	expire()
	seen(true, "none", "found", "none", "none")
}

func TestChecksThatGitHubCouldNotReturnAreUnknownRatherThanAbsent(t *testing.T) {
	gh := newFakeGitHub(t)
	nodes := []string{node("1", "OPEN", "MERGEABLE", "null", detailFieldsOfFake),
		node("2", "OPEN", "MERGEABLE", "null", detailFieldsOfFake),
		node("3", "OPEN", "MERGEABLE", `{"state":"SUCCESS"}`, detailFieldsOfFake)}
	write(t, gh.answer, `{"data":{"repository":{`+strings.Join(nodes, ",")+`}},"errors":[`+
		`{"path":["repository","p1","commits","nodes",0,"commit","statusCheckRollup"]},`+
		`{"path":["repository","p2"]},{"path":["repository","p3","commits"]},{"type":"NOT_FOUND"}]}`)
	g := &GitHub{}
	list, listOK := g.Pulls("owner/name", []int{1, 2, 3})
	details, detailsOK := g.Details("owner/name", []int{1, 2, 3})
	if !listOK || !detailsOK || len(list) != 3 || len(details) != 3 {
		t.Fatalf("%v %v %+v %+v", listOK, detailsOK, list, details)
	}
	for i, want := range []string{"unknown", "none", "passed"} {
		if list[i].Checks != want || details[i].Checks != want {
			t.Errorf("%d: %s %s（%s のはず）", i+1, list[i].Checks, details[i].Checks, want)
		}
	}
}

func TestANumberWithoutAValueMakesTheRepositoryUnreadButLeavesTheOtherPullsAsTheyAre(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.say(node("1", "OPEN", "MERGEABLE", "null", detailFieldsOfFake), `"p2":null`)
	g := &GitHub{}
	for range [2]int{} {
		list, listOK := g.Pulls("owner/name", []int{1, 2})
		details, detailsOK := g.Details("owner/name", []int{1, 2})
		if listOK || detailsOK || len(list) != 1 || len(details) != 1 || list[0].Conflict != "none" || details[0].Conflict != "none" {
			t.Fatalf("%v %v %+v %+v", listOK, detailsOK, list, details)
		}
	}
}

func TestAFailedQuestionKeepsTheLastValueAndWaitsTenSeconds(t *testing.T) {
	gh := newFakeGitHub(t)
	g := &GitHub{}
	gh.say(openNode("1"))
	g.Pulls("owner/name", []int{1})
	expire := func() {
		g.repos["owner/name"].list[1].until -= domain.Instant(domain.Minute / 6)
	}
	for i, broken := range []string{"not json", `{"data":{"repository":null}}`, ""} {
		write(t, gh.answer, broken)
		expire()
		for range [2]int{} {
			found, ok := g.Pulls("owner/name", []int{1})
			if ok || !reflect.DeepEqual(numbersOf(found), []int{1}) || len(gh.asked()) != i+2 {
				t.Fatalf("%q: %v %v・%d 回", broken, ok, numbersOf(found), len(gh.asked()))
			}
		}
	}
	gh.say(openNode("1"))
	expire()
	if _, ok := g.Pulls("owner/name", []int{1}); !ok {
		t.Fatal("聞けるようになった後")
	}
}

func TestASlowPullQuestionIsGivenUp(t *testing.T) {
	isolate(t, "exec sleep 20")
	if pullLimit != 5*time.Second {
		t.Fatalf("上限 %s", pullLimit)
	}
	start := clock.Now()
	found, ok := (&GitHub{limit: 200 * time.Millisecond}).Pulls("owner/name", []int{1})
	if ok || len(found) != 0 || clock.Now().Since(start) > 5*domain.Span(time.Second/time.Millisecond) {
		t.Fatalf("時間切れ: %v %+v", ok, found)
	}
}

func TestOneRepositoryIsAskedOnceAtATimeAndABadNameIsNeverAsked(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.say(openNode("1"))
	g := &GitHub{}
	var all errgroup.Group
	all.SetLimit(4)
	for range [4]int{} {
		all.Go(func() error {
			g.Pulls("owner/name", []int{1})
			return nil
		})
	}
	if err := all.Wait(); err != nil || len(gh.asked()) != 1 {
		t.Fatalf("同時の問い合わせ: %v %d 回", err, len(gh.asked()))
	}
	if _, ok := g.Pulls("-owner/name", []int{1}); ok || len(gh.asked()) != 1 {
		t.Fatalf("- で始まる名を聞いた: %q", gh.asked())
	}
}
