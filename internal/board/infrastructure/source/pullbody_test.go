//declscope:core

package source

import (
	"reflect"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
)

func bodyNode(extra string) string {
	return `"p1":{"number":1,"state":"MERGED","body":"a\r\nb","headRefOid":"abc","createdAt":"2026-01-02T03:04:05Z"` + extra + `}`
}

func edits(more bool) string {
	next := "false"
	if more {
		next = "true"
	}
	return `,"userContentEdits":{"pageInfo":{"hasNextPage":` + next + `},"nodes":[` +
		`{"id":"E2","createdAt":"2026-01-03T00:00:00Z","editor":{"isViewer":true}},` +
		`{"id":"E3","createdAt":"2026-01-04T00:00:00Z","editor":{}},` +
		`{"id":"E4","createdAt":"2026-01-05T00:00:00Z","editor":null},{"id":"E1","createdAt":"2026-01-02T03:04:05Z"}]}`
}

func TestTheBodyIsReadWithItsHistoryEveryTime(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.say(bodyNode(`,"repository":{"isPrivate":true}` + edits(false)))
	g := &GitHub{}
	got, ok := g.PullBody("owner/name", 1)
	want := pulls.NewVideoBody("a\r\nb", "abc", pulls.StateMerged, true, []pulls.VideoEdit{pulls.NewVideoEdit("E2", true), pulls.NewVideoEdit("E3", false), pulls.NewVideoEdit("E4", false)})
	if !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("%v %+v", ok, got)
	}
	g.PullBody("owner/name", 1)
	asked := strings.Join(gh.asked(), "\n")
	if strings.Count(asked, "userContentEdits") != 2 {
		t.Fatal("控えを返した", asked)
	}
}

func TestAMergedPullIsReadAgainAfterAFailedFreshRead(t *testing.T) {
	gh := newFakeGitHub(t)
	merged := func(body string) string {
		return node("1", "MERGED", "UNKNOWN", "null", `"title":"t","body":"`+body+`","additions":1,"deletions":1,`)
	}
	gh.say(merged("前"))
	g := &GitHub{}
	g.Details("owner/name", []int{1})
	gh.say(`"p1":null`)
	g.Fresh("owner/name", 1)
	gh.say(merged("後"))
	if got, ok := g.Details("owner/name", []int{1}); !ok || len(got) != 1 || got[0].Body != "後" {
		t.Fatalf("%v %+v", ok, got)
	}
}

func TestWhatGitHubDoesNotAnswerIsNotTakenAsSafe(t *testing.T) {
	gh := newFakeGitHub(t)
	for name, extra := range map[string]string{"欄が無い": "", "欄が null": `,"repository":null,"userContentEdits":null`, "多すぎる": edits(true)} {
		gh.say(bodyNode(extra))
		got, ok := (&GitHub{}).PullBody("owner/name", 1)
		if !ok || got.Private() || pulls.OtherEdits(got, got, false) != pulls.VideoUnchecked {
			t.Errorf("%s: %v %+v", name, ok, got)
		}
	}
	for name, node := range map[string]string{"PR が無い": `"p1":null`, "本文が無い": `"p1":{"number":1,"state":"OPEN","headRefOid":"abc"}`} {
		gh.say(node)
		if _, ok := (&GitHub{}).PullBody("owner/name", 1); ok {
			t.Error(name)
		}
	}
}

func TestAnEditInTheSecondThePullWasMadeIsNotTakenForTheCreation(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.say(bodyNode(`,"userContentEdits":{"pageInfo":{"hasNextPage":false},"nodes":[` +
		`{"id":"E3","createdAt":"2026-01-03T00:00:00Z","editor":{"isViewer":true}},` +
		`{"id":"E2","createdAt":"2026-01-02T03:04:05Z","editor":{}},{"id":"E1","createdAt":"2026-01-02T03:04:05Z"}]}`))
	got, ok := (&GitHub{}).PullBody("owner/name", 1)
	if !ok || pulls.OtherEdits(got, got, false) != pulls.VideoUnchecked {
		t.Fatalf("%v %+v", ok, got)
	}
}
