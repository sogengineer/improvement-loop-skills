//declscope:core

package boardhttp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/board/application/pullflow"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/boardrecord"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/pullwrite"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/source"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
)

const changeHead = "0123456789abcdef0123456789abcdef01234567"

type changeSite struct {
	*site
	dir     string
	asked   chan int
	release chan bool
	quit    context.CancelFunc
}

func changeNode(number int, state string) string {
	n := strconv.Itoa(number)
	return `"p` + n + `":{"number":` + n + `,"url":"u","state":"` + state + `","isDraft":false,"mergeable":"MERGEABLE","headRefOid":"` + changeHead +
		`","baseRefName":"main","isMergeQueueEnabled":false,"changedFiles":1,"createdAt":"2026-01-02T03:04:05Z","commits":{"nodes":[{"commit":{"statusCheckRollup":null}}]}}`
}

// WHY: 本物の gh が PATH に残ると試験が GitHub へ書くので、偽の gh を必ず先頭に置く
func newChangeSite(t *testing.T) *changeSite {
	t.Helper()
	s := &changeSite{dir: t.TempDir(), asked: make(chan int, 8), release: make(chan bool, 8)}
	bin := t.TempDir()
	script := `#!/bin/sh
d="` + s.dir + `"
printf '%s\n' "$1 $2" >> "$d/calls"
case "$*" in
*"pr merge"*) : > "$d/sending"; while [ -f "$d/hold" ]; do sleep 0.01; done; : > "$d/merged" ;;
*graphql*) if [ -f "$d/merged" ]; then cat "$d/after"; else cat "$d/before"; fi ;;
*actions/runs*) : > "$d/checked" ;;
esac
`
	if err := errors.Join(os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o600), os.Chmod(filepath.Join(bin, "gh"), 0o700)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	s.site, _ = pullSite(t, loopOn("a", "owner/one"), loopOn("l", "local:x"))
	s.answer("before", "OPEN")
	s.answer("after", "MERGED")
	gh := &source.GitHub{}
	s.server.GitHub, s.server.SetApprove = gh, source.SetApprove
	s.server.Flow = &pullflow.Flow{
		GitHub: pullwrite.New(gh, io.Discard), Record: boardrecord.New(), Theme: s.server.Held,
		Needed: source.ApproveNeeded, Now: clock.Now, Wait: clock.Wait,
		Confirm: func(ctx context.Context, count int) bool {
			s.asked <- count
			select {
			case ok := <-s.release:
				return ok
			case <-ctx.Done():
				return false
			}
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.quit = cancel
	var running errgroup.Group
	running.SetLimit(1)
	running.Go(func() error {
		s.server.RunMerges(ctx)
		return nil
	})
	t.Cleanup(func() {
		cancel()
		if err := running.Wait(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func (s *changeSite) answer(name, state string) {
	s.t.Helper()
	body := `{"data":{"repository":{` + changeNode(7, state) + `,` + changeNode(9, state) + `}}}`
	if err := os.WriteFile(filepath.Join(s.dir, name), []byte(body), 0o600); err != nil {
		s.t.Fatal(err)
	}
}

func seenPull(number int) string {
	return `{"repo":"owner/one","number":` + strconv.Itoa(number) + `,"base":"main","head":"` + changeHead + `"}`
}

func mergeItem(lane string, seen ...string) string {
	return `{"loop":"a","lane":"` + lane + `","pulls":[` + strings.Join(seen, ",") + `]}`
}

func (s *changeSite) appears(name string, tries int) bool {
	for i := 0; i < tries; i++ {
		if _, err := os.Stat(filepath.Join(s.dir, name)); err == nil {
			return true
		}
		clock.Sleep(5 * time.Millisecond)
	}
	return false
}

func (s *changeSite) finished() boardview.MergeBatch {
	s.t.Helper()
	for i := 0; i < 1000; i++ {
		if got := s.server.Flow.Merging(); got != nil && got.EndedAt != nil {
			return *got
		}
		clock.Sleep(5 * time.Millisecond)
	}
	s.t.Fatal("まとめてマージが終わらない")
	return boardview.MergeBatch{}
}

func TestChangePathsLookUnknownWithoutAFlow(t *testing.T) {
	s := newSite(t)
	app := newAppSite(t)
	for name, ask := range map[string]func(method, path string) *httptest.ResponseRecorder{
		"ブラウザ版": func(method, path string) *httptest.ResponseRecorder {
			return s.post(path, `{}`, func(r *http.Request) { r.Method = method })
		},
		"アプリ": func(method, path string) *httptest.ResponseRecorder { return app.ask(method, path, `{}`, nil) },
	} {
		for _, path := range []string{pullPath, mergePath, settingsPath} {
			got, unknown := ask(http.MethodPost, path), ask(http.MethodPost, "/none")
			if got.Code != http.StatusMethodNotAllowed || got.Code != unknown.Code || got.Body.String() != unknown.Body.String() {
				t.Errorf("%s %s: %d %s", name, path, got.Code, got.Body)
			}
		}
	}
}

func TestBadMergeBodiesStartNothing(t *testing.T) {
	s := newChangeSite(t)
	items := make([]string, 0, mergeLimit+1)
	for i := 0; i <= mergeLimit; i++ {
		items = append(items, mergeItem("r1/"+strconv.Itoa(i), seenPull(7)))
	}
	one := mergeItem("r1/甲", seenPull(7))
	for name, body := range map[string]string{
		"0個": `{"items":[]}`, "51個": `{"items":[` + strings.Join(items, ",") + `]}`, "同じ要求が2回": `{"items":[` + one + `,` + one + `]}`,
		"レーンが空": `{"items":[` + mergeItem("", seenPull(7)) + `]}`, "PR が空": `{"items":[` + mergeItem("r1/甲") + `]}`,
		"ループが空": `{"items":[{"loop":"","lane":"r1/甲","pulls":[` + seenPull(7) + `]}]}`,
		"知らない欄": `{"items":[` + one + `],"more":1}`, "PR の知らない欄": `{"items":[` + mergeItem("r1/甲", `{"repo":"o/r","force":true}`) + `]}`,
	} {
		s.expect(name, s.post(mergePath, body, nil), 400, refused)
	}
	s.expect("合言葉が無い", s.post(mergePath, `{"items":[`+one+`]}`, setHeader(tokenHeader)), 403, refused)
	if got := s.server.Flow.Merging(); got != nil {
		t.Fatalf("始めた: %+v", got)
	}
}

func TestOneMergeRunsAtATimeAndIsNotTiedToTheRequest(t *testing.T) {
	s := newChangeSite(t)
	s.server.Flow.Needed = func(string) bool { return false }
	body := `{"items":[` + mergeItem("r1/甲", seenPull(7)) + `]}`
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	s.expect("始める", s.post(mergePath, body, func(r *http.Request) { *r = *r.WithContext(gone) }), 202, started)
	if count := <-s.asked; count != 1 {
		t.Fatal("本数", count)
	}
	s.expect("2つ目", s.post(mergePath, body, nil), 409, busy)
	if got := s.get("/pulls.json").Body.String(); !strings.Contains(got, `"canMerge":true`) || !strings.Contains(got, `"phase":"confirming"`) {
		t.Fatal(got)
	}
	s.release <- true
	got := s.finished()
	if got.Phase != "done" || len(got.Items) != 1 || got.Items[0].Result != "merged" {
		t.Fatalf("%+v", got)
	}
	s.expect("終わった後", s.post(mergePath, body, nil), 202, started)
	<-s.asked
	s.release <- false
	if got := s.finished(); got.Phase != "canceled" {
		t.Fatalf("%+v", got)
	}
}

func TestTheOwnerIsNoLongerAskedOnceTheAppEnds(t *testing.T) {
	s := newChangeSite(t)
	s.expect("始める", s.post(mergePath, `{"items":[`+mergeItem("r1/甲", seenPull(7))+`]}`, nil), 202, started)
	<-s.asked
	s.quit()
	if got := s.finished(); got.Phase != "canceled" || got.Items[0].Result != "unsent" {
		t.Fatalf("%+v", got)
	}
}

func TestReadsCarryTheApprovalAndTheReason(t *testing.T) {
	s := newChangeSite(t)
	got := s.pulls()
	i := slices.IndexFunc(got.Pulls, func(p boardview.LoopPull) bool { return p.Number == 7 })
	if i < 0 || got.Pulls[i].Blocked != "unapproved" || got.Pulls[i].Approve == nil || !got.Pulls[i].Approve.Needed || got.Pulls[i].Base != "main" {
		t.Fatalf("%+v", got.Pulls)
	}
	s.server.Flow = nil
	if got := s.pulls(); got.CanMerge || got.Merging != nil || got.Pulls[0].Approve != nil || got.Pulls[0].Blocked != "refused" {
		t.Fatalf("%+v", got)
	}
}

func TestPullActsAreAnsweredWithTheNumberForTheWord(t *testing.T) {
	s := newChangeSite(t)
	ask := func(act, seen string) *httptest.ResponseRecorder {
		return s.post(pullPath+"?loop=a", `{"lane":"r1/甲","act":"`+act+`","pulls":[`+seen+`]}`, nil)
	}
	s.expect("取り消し", ask("withdraw", seenPull(7)), 200, recorded)
	s.expect("知らない操作", ask("merge", seenPull(7)), 400, refused)
	s.expect("知らない欄", s.post(pullPath+"?loop=a", `{"lane":"r1/甲","act":"withdraw","pulls":[],"x":1}`, nil), 400, refused)
	s.expect("先頭が違う", ask("approve", strings.Replace(seenPull(7), changeHead, strings.Repeat("1", 40), 1)), 409, "moved")
	s.answer("before", "CLOSED")
	s.expect("閉じている", ask("approve", seenPull(7)), 409, "closed")
	if err := os.WriteFile(filepath.Join(s.dir, "before"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s.expect("聞けない", ask("approve", seenPull(7)), 500, failed)
	marks, err := boardrecord.New().Marks()
	if err != nil || len(marks) != 1 {
		t.Fatal(marks, err)
	}
}

func TestSettingsTakeOnlyAListedGitHubRepository(t *testing.T) {
	s := newChangeSite(t)
	ask := func(repo, mode string) *httptest.ResponseRecorder {
		body, err := json.Marshal(map[string]string{"repo": repo, "approve": mode})
		if err != nil {
			t.Fatal(err)
		}
		return s.post(settingsPath, string(body), nil)
	}
	for name, one := range map[string][2]string{"並んでいない": {"owner/none", "optional"}, "手元だけ": {"local:x", "optional"}, "知らない値": {"owner/one", "none"}} {
		s.expect(name, ask(one[0], one[1]), 400, refused)
	}
	s.expect("書く", ask("owner/one", "optional"), 200, recorded)
	if source.ApproveNeeded("owner/one") {
		t.Fatal("書かれていない")
	}
	s.server.SetApprove = func(string, string) error { return errors.New("書けない") }
	s.expect("書けない", ask("owner/one", "required"), 500, failed)
}

func TestSettingsAndWithdrawalsAreBusyWhileSending(t *testing.T) {
	s := newChangeSite(t)
	s.server.Flow.Needed = func(string) bool { return false }
	hold := filepath.Join(s.dir, "hold")
	if err := os.WriteFile(hold, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s.expect("始める", s.post(mergePath, `{"items":[`+mergeItem("r1/甲", seenPull(7))+`]}`, nil), 202, started)
	<-s.asked
	s.release <- true
	if !s.appears("sending", 1000) {
		t.Error("マージの命令が来ない")
	}
	s.expect("切り替え", s.post(settingsPath, `{"repo":"owner/one","approve":"required"}`, nil), 409, busy)
	withdraw := `{"lane":"r1/甲","act":"withdraw","pulls":[` + seenPull(7) + `]}`
	s.expect("取り消し", s.post(pullPath+"?loop=a", withdraw, nil), 409, busy)
	if err := os.Remove(hold); err != nil {
		t.Fatal(err)
	}
	if got := s.finished(); got.Items[0].Result != "merged" {
		t.Fatalf("%+v", got)
	}
}

// WHY: 正しければ、送る前の読み直しは書き終わりを待つので、どれだけ待っても命令は来ない
func TestMergeWaitsForASwitchBeingWritten(t *testing.T) {
	s := newChangeSite(t)
	var required atomic.Bool
	s.server.Flow.Needed = func(string) bool { return required.Load() }
	writing, written := make(chan struct{}), make(chan struct{})
	begun := sync.OnceFunc(func() { close(writing) })
	s.server.SetApprove = func(string, string) error {
		begun()
		<-written
		required.Store(true)
		return nil
	}
	var switching errgroup.Group
	switching.SetLimit(1)
	switching.Go(func() error {
		defer begun()
		if got := s.post(settingsPath, `{"repo":"owner/one","approve":"required"}`, nil); got.Code != http.StatusOK {
			return errors.New(got.Body.String())
		}
		return nil
	})
	<-writing
	if got := s.post(mergePath, `{"items":[`+mergeItem("r1/甲", seenPull(7))+`]}`, nil); got.Code == http.StatusAccepted {
		<-s.asked
		s.release <- true
	}
	if !s.appears("checked", 1000) {
		t.Error("確かめが終わらない")
	}
	sent := s.appears("sending", 40)
	close(written)
	if err := switching.Wait(); err != nil {
		t.Fatal(err)
	}
	if got := s.finished(); sent || got.Items[0].Result != "unapproved" {
		t.Fatalf("%v %+v", sent, got)
	}
}

func TestTheFlowSeesOnlyTheLiveThemeOfTheNamedLoop(t *testing.T) {
	s := newChangeSite(t)
	theme, ok := s.server.Held("a", "r1/丙")
	if !ok || theme.Repo != "owner/one" || !theme.Waiting || theme.Pulling || !slices.Equal(theme.Numbers, []int{9}) {
		t.Fatalf("%v %+v", ok, theme)
	}
	for _, one := range [][2]string{{"none", "r1/丙"}, {"a", "r1/none"}} {
		if _, ok := s.server.Held(one[0], one[1]); ok {
			t.Error(one)
		}
	}
}
