//declscope:core

package boardhttp

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

const secondLane = "loop=a&lane=r1%2F%E7%94%B2"

func hitPull(number int, at int64, head string) boardview.Pull {
	return boardview.Pull{Number: number, State: "open", Conflict: "found", Head: head, BaseHead: "base", BaseAt: &at}
}

func spotsOf(asked *[]string) func(string, string, message.Language) boardview.PullConflicts {
	return func(base, head string, _ message.Language) boardview.PullConflicts {
		*asked = append(*asked, base+" "+head)
		return boardview.PullConflicts{Known: head != "bad", Files: []boardview.ConflictFile{{Path: head, Mine: []string{}, Theirs: []string{}}}, More: 1}
	}
}

func TestConflictsAreAskedOnlyForOpenPullsThatClash(t *testing.T) {
	number := func(n int) boardview.PR { return boardview.PR{Number: &n} }
	theme := boardview.Theme{Lane: "r1/甲", PRs: []boardview.PR{number(1), number(2)}}
	clean := boardview.Pull{Number: 2, State: "open", Conflict: "none"}
	merged := boardview.Pull{Number: 1, State: "merged", Conflict: "found"}
	noTime := hitPull(1, 0, "a")
	noTime.BaseAt = nil
	five, seven := int64(5), int64(7)
	one := func(n int, known bool, at *int64, path string) boardview.PullConflicts {
		return boardview.PullConflicts{Number: n, Known: known, MovedAt: at, Files: []boardview.ConflictFile{{Path: path, Mine: []string{}, Theirs: []string{}}}, More: 1}
	}
	none := []boardview.PullConflicts{}
	for name, c := range map[string]struct {
		pulls       []boardview.Pull
		down, known bool
		want        []boardview.PullConflicts
	}{
		"ぶつからない":         {pulls: []boardview.Pull{merged, clean}, known: true, want: none},
		"1本だけ":           {pulls: []boardview.Pull{hitPull(1, 5, "a"), clean}, known: true, want: []boardview.PullConflicts{one(1, true, &five, "a")}},
		"2本とも":           {pulls: []boardview.Pull{hitPull(1, 7, "a"), hitPull(2, 5, "bad")}, known: true, want: []boardview.PullConflicts{one(1, true, &seven, "a"), one(2, false, &five, "bad")}},
		"先頭の時刻が分からない":    {pulls: []boardview.Pull{noTime, clean}, known: true, want: []boardview.PullConflicts{one(1, true, nil, "a")}},
		"GitHub に聞けない":   {pulls: []boardview.Pull{hitPull(1, 7, "a"), clean}, down: true, want: none},
		"返らない番号がある":      {pulls: []boardview.Pull{hitPull(1, 7, "a")}, want: none},
		"PR の並びが1つも返らない": {pulls: []boardview.Pull{}, want: none},
	} {
		t.Run(name, func(t *testing.T) {
			var asked []string
			s, fake := pullSite(t, loopOn("a", "owner/one"))
			fake.give = c.pulls
			if c.down {
				fake.down = "owner/one"
			}
			s.loops[0].Conflicts = spotsOf(&asked)
			got := s.server.themeConflicts(s.loops[0], theme, message.Japanese)
			if got.Known != c.known || !reflect.DeepEqual(got.Pulls, c.want) || len(asked) != len(c.want) {
				t.Fatalf("%+v %v", got, asked)
			}
		})
	}
}

func TestConflictRouteAnswersAndRefusesLikeOnePull(t *testing.T) {
	s, fake := pullSite(t, loopOn("a", "owner/one"), loopOn("b", "local:0123"))
	fake.give = []boardview.Pull{hitPull(7, 5, "a")}
	var asked []string
	s.loops[0].Conflicts, s.loops[1].Conflicts = spotsOf(&asked), spotsOf(&asked)
	get := func(query string) *httptest.ResponseRecorder { return s.get("/conflict.json?" + query) }
	body := get(secondLane).Body.String()
	want := `{"schema":2,"known":true,"pulls":[{"number":7,"known":true,"movedAt":5,"files":[{"path":"a","mine":[],"theirs":[]}],"more":1,"documents":0}]}`
	if body != want || !reflect.DeepEqual(asked, []string{"base a"}) {
		t.Fatalf("%s %v", body, asked)
	}
	if got := get("loop=b&lane=r1%2F%E7%94%B2").Body.String(); got != `{"schema":2,"known":true,"pulls":[]}` || len(asked) != 1 {
		t.Fatalf("GitHub の外: %s %v", got, asked)
	}
	s.loops[0].Conflicts = nil
	var none boardview.ThemeConflicts
	if err := json.Unmarshal(get(secondLane).Body.Bytes(), &none); err != nil || none.Known {
		t.Fatalf("調べる口が無い: %+v %v", none, err)
	}
	for _, query := range []string{"loop=none&lane=r1%2F%E7%94%B2", "loop=a&lane=r1%2Fnone", "loop=a"} {
		if code := get(query).Code; code != http.StatusNotFound {
			t.Errorf("%s: %d", query, code)
		}
	}
	r := httptest.NewRequest(http.MethodPost, "/conflict.json", nil)
	r.Host = testHost
	if code := s.serve(r).Code; code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", code)
	}
	s.loops[0].Read = func() (boardview.Snapshot, error) { return boardview.Snapshot{}, errors.New("読めない") }
	s.server.kept = nil
	if code := get(secondLane).Code; code != http.StatusServiceUnavailable {
		t.Errorf("読めない記録: %d", code)
	}
}

func TestTheHeadOfTheBaseIsNotServedWithThePulls(t *testing.T) {
	s, fake := pullSite(t, loopOn("a", "owner/one"))
	fake.give = []boardview.Pull{hitPull(7, 987654321, "a")}
	for _, path := range []string{"/pulls.json", "/pull.json?" + secondLane} {
		body := s.get(path).Body.String()
		lower := strings.ToLower(body)
		if !strings.Contains(body, `"number":7`) || strings.Contains(body, "987654321") || strings.Contains(lower, "basehead") || strings.Contains(lower, "baseat") {
			t.Errorf("%s: %s", path, body)
		}
	}
}
