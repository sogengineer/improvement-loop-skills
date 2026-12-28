//declscope:core

package boardhttp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type pullFake struct {
	mu    sync.Mutex
	down  string
	asked []string
	give  []boardview.Pull
}

func (f *pullFake) note(repo string, numbers []int) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	text := repo
	for _, n := range numbers {
		text += " " + strconv.Itoa(n)
	}
	f.asked = append(f.asked, text)
	slices.Sort(f.asked)
	return repo != f.down
}

func (f *pullFake) Pulls(repo string, numbers []int) ([]boardview.Pull, bool) {
	ok := f.note(repo, numbers)
	if f.give != nil {
		return f.give, ok
	}
	if !ok {
		return nil, false
	}
	var out []boardview.Pull
	for i := len(numbers) - 1; i >= 0; i-- {
		out = append(out, boardview.Pull{Repo: repo, Number: numbers[i]})
	}
	return out, true
}

func (f *pullFake) Details(repo string, numbers []int) ([]boardview.PullDetail, bool) {
	found, ok := f.Pulls(repo, numbers)
	out := make([]boardview.PullDetail, 0, len(found))
	for _, p := range found {
		out = append(out, boardview.PullDetail{Pull: p, Runs: []boardview.CheckRun{}})
	}
	return out, ok
}

// WHY: 周をまたぐ記録は、周の番号を持つ行で積まないと受け付けられない
func published(t *testing.T, states map[string]string, nextRound bool) []domain.Entry {
	t.Helper()
	b := &briefed{t: t, at: minute, rec: domain.NewRecord()}
	b.add(domain.NewLoopStartedEntry(b.at, "go-2", "digest", 2))
	run := func(round int, lane string, id domain.StepID, out result.Step) {
		token := b.rec.Lane(lane).Token() + 1
		b.add(domain.NewIssuedEntry(domain.NewStamp(b.at, round, lane, token), b.run(lane, id), b.at+minute))
		raw, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		closes := id == domain.StepPublish || id == domain.StepRetro
		e, err := domain.NewJudgedEntry(domain.NewStamp(b.at, round, lane, token), b.run(lane, id), domain.GatePass, closes, string(raw))
		if err != nil {
			t.Fatal(err)
		}
		b.add(e)
	}
	names := []string{"甲", "乙", "丙"}
	var requests []result.Request
	for _, name := range names {
		if states[name] != "" {
			requests = append(requests, result.Request{ID: name, Title: name, Source: "ai", Verdict: "adopt", Theme: name})
		}
	}
	run(1, "r1", domain.StepIntake, result.Step{Intake: &result.Intake{Requests: requests}})
	for i, name := range names {
		if state := states[name]; state != "" {
			run(1, "r1/"+name, domain.StepPublish, result.Step{Publish: &result.Publish{Number: 7 + i, State: state}})
		}
	}
	if nextRound {
		run(1, "r1", domain.StepRetro, result.Step{})
		run(2, "r2", domain.StepIntake, result.Step{Intake: &result.Intake{Requests: []result.Request{
			{ID: "n", Title: "次", Source: "ai", Verdict: "adopt", Theme: "次"}}}})
	}
	return b.entries
}

func pullSite(t *testing.T, snaps ...boardview.Loop) (*site, *pullFake) {
	t.Helper()
	s, fake := newSite(t), &pullFake{}
	s.server.GitHub = fake
	s.loops = nil
	records := [][]domain.Entry{
		published(t, map[string]string{"甲": "draft", "乙": "merged", "丙": "open"}, false),
		published(t, map[string]string{"甲": "open"}, false),
		published(t, map[string]string{"甲": "merged"}, true),
	}
	for i, l := range snaps {
		entries := records[i]
		s.loops = append(s.loops, boardview.LoopSource{Loop: l, Read: func() (boardview.Snapshot, error) {
			return boardview.Snapshot{Entries: entries, Held: true}, nil
		}})
	}
	return s, fake
}

func loopOn(key, repo string) boardview.Loop {
	return boardview.Loop{Key: key, Repo: boardview.Label{ID: repo}}
}

func (s *site) pulls() boardview.Pulls {
	s.t.Helper()
	w := s.get("/pulls.json")
	var got boardview.Pulls
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
		s.t.Fatalf("%d %s %v", w.Code, w.Body, err)
	}
	return got
}

func listed(p boardview.Pulls) []string {
	out := make([]string, 0, len(p.Pulls))
	for _, one := range p.Pulls {
		out = append(out, one.Loop+" "+one.Lane+" "+one.Repo+" "+strconv.Itoa(one.Number))
	}
	return out
}

func TestOpenPullsAreAskedOncePerRepositoryAndAFailedOneIsNamed(t *testing.T) {
	s, fake := pullSite(t, loopOn("a", "owner/one"), loopOn("b", "owner/two"), loopOn("c", "owner/one"))
	got := s.pulls()
	want := []string{"a r1/甲 owner/one 7", "a r1/丙 owner/one 9", "b r1/甲 owner/two 7"}
	if !reflect.DeepEqual(listed(got), want) || got.Unknown == nil || len(got.Unknown) != 0 || got.Schema != boardview.Schema {
		t.Fatalf("%v %v", listed(got), got.Unknown)
	}
	if !reflect.DeepEqual(fake.asked, []string{"owner/one 7 9", "owner/two 7"}) {
		t.Fatalf("聞いた先 %v（終わった PR は聞かない）", fake.asked)
	}
	fake.down = "owner/two"
	got = s.pulls()
	if !reflect.DeepEqual(listed(got), want[:2]) || !reflect.DeepEqual(got.Unknown, []string{"owner/two"}) {
		t.Fatalf("片方が落ちる: %v %v", listed(got), got.Unknown)
	}
}

func TestARepositoryOutsideGitHubIsNeverAsked(t *testing.T) {
	s, fake := pullSite(t, loopOn("a", "local:0123"))
	if w := s.get("/pulls.json"); !strings.Contains(w.Body.String(), `"pulls":[],"unknown":[]`) {
		t.Fatalf("%s", w.Body)
	}
	if w := s.get("/pull.json?loop=a&lane=r1%2F%E7%94%B2"); !strings.Contains(w.Body.String(), `"pulls":[],"unknown":[]`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if len(fake.asked) != 0 {
		t.Fatalf("聞いた %v", fake.asked)
	}
}

func TestOnePullIsServedForEndedAndPastThemes(t *testing.T) {
	s, fake := pullSite(t, loopOn("a", "owner/one"), loopOn("b", "owner/two"), loopOn("c", "owner/three"))
	get := func(loop, lane string) (int, boardview.ThemePulls) {
		t.Helper()
		w := s.get("/pull.json?loop=" + loop + "&lane=" + lane)
		var got boardview.ThemePulls
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%d %s %v", w.Code, w.Body, err)
		}
		return w.Code, got
	}
	for loop, lane := range map[string]string{"a": "r1%2F%E4%B9%99", "c": "r1%2F%E7%94%B2"} {
		if code, got := get(loop, lane); code != http.StatusOK || len(got.Pulls) != 1 {
			t.Fatalf("終わったテーマ %s: %d %+v", loop, code, got)
		}
	}
	if code, got := get("c", "r2%2F%E6%AC%A1"); code != http.StatusOK || got.Pulls == nil || len(got.Pulls) != 0 || len(got.Unknown) != 0 {
		t.Fatalf("PR の無いテーマ: %d %+v", code, got)
	}
	fake.down = "owner/two"
	if code, got := get("b", "r1%2F%E7%94%B2"); code != http.StatusOK || !reflect.DeepEqual(got.Unknown, []string{"owner/two"}) {
		t.Fatalf("聞けない: %d %+v", code, got)
	}
	for _, path := range []string{"/pull.json?loop=none&lane=r1%2F%E7%94%B2", "/pull.json?loop=a&lane=r1%2Fnone", "/pull.json?loop=a"} {
		if code := s.get(path).Code; code != http.StatusNotFound {
			t.Errorf("%s: %d", path, code)
		}
	}
	for _, path := range []string{"/pulls.json", "/pull.json"} {
		r := httptest.NewRequest(http.MethodPost, path, nil)
		r.Host = testHost
		if code := s.serve(r).Code; code != http.StatusMethodNotAllowed {
			t.Errorf("POST %s: %d", path, code)
		}
	}
}
