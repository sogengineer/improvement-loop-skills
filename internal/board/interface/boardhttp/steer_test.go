//declscope:core

package boardhttp

import (
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/source"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
)

const steerBody = `{"lane":"r1/甲","text":"-x"}`

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(body), 0o600)); err != nil {
		t.Fatal(err)
	}
}

func themeRecord(t *testing.T) *briefed {
	b := &briefed{t: t, at: minute, rec: domain.NewRecord()}
	b.add(domain.NewLoopStartedEntry(b.at, "go-2", "digest", 1))
	b.step("r1", domain.StepIntake, domain.GatePass, result.Step{Intake: &result.Intake{Requests: []result.Request{
		{ID: "甲", Title: "甲", Source: "ai", Verdict: "adopt", Theme: "甲"}}}})
	return b
}

func steerSite(t *testing.T, b *briefed) *site {
	s := newSite(t)
	s.snap = boardview.Snapshot{Entries: b.entries, Held: true}
	return s
}

func TestSteeringIsSentOnlyWhenTheEngineWouldTakeIt(t *testing.T) {
	open := themeRecord(t)
	full := themeRecord(t)
	for range [20]struct{}{} {
		full.add(domain.NewSteeredEntry(full.stamp("r1/甲", 0), "前の指定"))
	}
	old := themeRecord(t)
	old.add(domain.NewBootedEntry(old.at, false).WithEngineVersion(""))
	publishing := themeRecord(t)
	publishing.start("r1/甲", domain.StepPublish)
	closed := themeRecord(t)
	closed.step("r1/甲", domain.StepPublish, domain.GatePass, result.Step{Publish: &result.Publish{Number: 1, State: "open"}})
	for _, c := range []struct {
		name string
		b    *briefed
		body string
		code int
		word string
	}{
		{"本文が無い", open, ``, 400, refused},
		{"レーンが無い", open, `{"text":"x"}`, 400, refused},
		{"知らない欄", open, `{"lane":"r1/甲","text":"x","more":1}`, 400, refused},
		{"空", open, `{"lane":"r1/甲","text":" \n "}`, 400, "empty"},
		{"長い", open, `{"lane":"r1/甲","text":"` + strings.Repeat("字", textLimit+1) + `"}`, 400, "long"},
		{"無いテーマ", open, `{"lane":"r1/乙","text":"x"}`, 409, "unknown"},
		{"周のレーン", open, `{"lane":"r1","text":"x"}`, 409, "unknown"},
		{"一杯", full, steerBody, 409, "full"},
		{"公開中", publishing, steerBody, 409, "publishing"},
		{"閉じた", closed, steerBody, 409, "closed"},
		{"古いランナー", old, steerBody, 409, "old_runner"},
	} {
		s := steerSite(t, c.b)
		s.expect(c.name, s.post(steerPath, c.body, nil), c.code, c.word)
		if len(s.calls) != 0 {
			t.Errorf("%s: 断ったのに書いた %v", c.name, s.calls)
		}
	}
}

func TestSteeringCallsTheOwnCommandAndReadsAgainWhenItFails(t *testing.T) {
	b := themeRecord(t)
	s := steerSite(t, b)
	s.expect("送る", s.post(steerPath, steerBody, nil), 200, recorded)
	if want := []string{"steer", "--config=/l/c.yaml", "--lane=r1/甲", "--text=-x"}; len(s.calls) != 1 || !slices.Equal(s.calls[0], want) {
		t.Fatalf("子のコマンド %v", s.calls)
	}
	s.code = 1
	s.expect("書けない", s.post(steerPath, steerBody, nil), 500, failed)
	s.server.Run = func(...string) int {
		b.start("r1/甲", domain.StepPublish)
		s.snap.Entries = b.entries
		return 1
	}
	s.expect("間に公開が始まった", s.post(steerPath, steerBody, nil), 409, "publishing")
	s.unread = errors.New("読めない")
	s.expect("読めない記録", s.post(steerPath, steerBody, nil), 500, failed)
}

func TestTheNewPostsAreGuardedLikeTheOthers(t *testing.T) {
	s := steerSite(t, themeRecord(t))
	for _, path := range []string{steerPath, requestPath} {
		s.expect("合言葉が無い "+path, s.post(path, `{}`, func(r *http.Request) { r.Header.Del(tokenHeader) }), 403, refused)
		s.expect("Origin が違う "+path, s.post(path, `{}`, func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") }), 403, refused)
		s.expect("大きすぎる "+path, s.post(path, `{}`, func(r *http.Request) { r.ContentLength = bodyLimit + 1 }), 413, refused)
		s.expect("無いループ "+path, s.post(path+"?loop=9", `{}`, nil), 404, refused)
		if w := s.get(path); w.Code != 405 || w.Header().Get("Allow") != "POST" {
			t.Errorf("GET %s: %d %v", path, w.Code, w.Header())
		}
	}
	if len(s.calls) != 0 {
		t.Fatalf("断ったのに書いた %v", s.calls)
	}
}

func TestARequestForTheNextRoundAnswersEveryCase(t *testing.T) {
	const name = "2026-01-02-board-1.md"
	quoted := func(n int) string { return strconv.Quote(strings.Repeat("a", n)) }
	var placed []string
	var broken error
	s := newSite(t)
	s.server.Log = io.Discard
	s.snap = boardview.Snapshot{Held: true, Inbox: []boardview.Queued{{Name: name, At: 5}}}
	s.loops[0].Place = func(title, body string) error {
		placed = append(placed, title+"|"+body)
		return broken
	}
	s.loops[0].Cancel = func(string) error { return broken }
	ask := func(what, body string, code int, word string) {
		t.Helper()
		s.expect(what, s.post(requestPath, body, nil), code, word)
	}
	for _, body := range []string{``, `{}`, `{"title":" "}`, `{"title":` + quoted(titleLimit+1) + `}`, `{"title":"a\nb"}`, `{"title":"a\r"}`,
		`{"title":"a","body":` + quoted(textLimit+1) + `}`, `{"cancel":"../x"}`, `{"cancel":"memo.md"}`, `{"cancel":"` + name + `","title":"a"}`, `{"title":"a","more":1}`} {
		ask(body[:min(len(body), 40)], body, 400, refused)
	}
	ask("上限ちょうど", `{"title":`+quoted(titleLimit)+`,"body":`+quoted(textLimit)+`}`, 200, recorded)
	ask("置く", `{"title":" 題 ","body":"本文"}`, 200, recorded)
	if len(placed) != 2 || placed[1] != "題|本文" {
		t.Fatalf("置いた物 %v", placed)
	}
	ask("取り消す", `{"cancel":"`+name+`"}`, 200, recorded)
	ask("並んでいない", `{"cancel":"2026-01-02-board-2.md"}`, 409, gone)
	broken = fs.ErrNotExist
	ask("間に拾われた", `{"cancel":"`+name+`"}`, 409, gone)
	broken = errors.New("書けない")
	ask("取り消せない", `{"cancel":"`+name+`"}`, 500, failed)
	ask("置けない", `{"title":"a"}`, 500, failed)
	s.unread = errors.New("読めない")
	ask("読めないのに置く", `{"title":"a"}`, 500, failed)
	ask("読めないのに取り消す", `{"cancel":"`+name+`"}`, 500, failed)
	s.unread, broken = nil, nil
	closed := themeRecord(t)
	s.snap = boardview.Snapshot{Entries: closed.entries, Held: true}
	placed = nil
	ask("次の周が無い", `{"title":"a"}`, 409, noRound)
	if len(placed) != 0 {
		t.Fatalf("次の周が無いのに置いた %v", placed)
	}
}

func TestCancellingARequestTheIntakeMayHaveReadSaysSo(t *testing.T) {
	const name = "2026-01-02-board-1.md"
	const checked, removed = domain.Instant(10), domain.Instant(12)
	run := domain.NewRun(domain.StepIntake, domain.NewTarget("", ""), 1)
	intake := func(at domain.Instant) domain.Entry {
		return domain.NewIssuedEntry(domain.NewStamp(at, 1, "r1", 1), run, at+minute)
	}
	passed, err := domain.NewJudgedEntry(domain.NewStamp(removed, 1, "r1", 1), run, domain.GatePass, false, `{}`)
	if err != nil {
		t.Fatal(err)
	}
	started := domain.NewLoopStartedEntry(1, "go-2", "digest", 1)
	const cancel, place = `{"cancel":"` + name + `"}`, `{"title":"題","body":""}`
	for _, c := range []struct {
		name                  string
		body                  string
		before, during, after []domain.Entry
		unread                error
		code                  int
		word                  string
	}{
		{"受け付けが起動していない", cancel, nil, nil, nil, nil, 200, recorded},
		{"確かめるのと同時に起動した", cancel, nil, []domain.Entry{intake(checked)}, nil, nil, 409, gone},
		{"外すのと同時に起動した", cancel, nil, []domain.Entry{intake(removed)}, nil, nil, 409, gone},
		{"外すまでに起動して、読み直す前に通った", cancel, nil, []domain.Entry{intake(checked), passed}, nil, nil, 409, gone},
		{"外した後に起動した", cancel, nil, nil, []domain.Entry{intake(removed + 1)}, nil, 200, recorded},
		{"外すまでに起動して、外した後にも起動した", cancel, nil, []domain.Entry{intake(checked)}, []domain.Entry{intake(removed + 1)}, nil, 409, gone},
		{"前から動いている受け付けの後に置いた", cancel, []domain.Entry{intake(3)}, nil, nil, nil, 200, recorded},
		{"外した後に読み直せない", cancel, nil, nil, nil, errors.New("読めない"), 409, gone},
		{"置くまでに起動しても、置いた物は残る", place, nil, []domain.Entry{intake(checked)}, nil, nil, 200, recorded},
	} {
		s, now := newSite(t), checked
		s.server.Now = func() domain.Instant { return now }
		s.snap = boardview.Snapshot{Entries: append([]domain.Entry{started}, c.before...), Held: true, Inbox: []boardview.Queued{{Name: name, At: 5}}}
		act := func() error {
			s.snap.Entries, now = append(slices.Clone(s.snap.Entries), c.during...), removed
			return nil
		}
		s.loops[0].Cancel = func(string) error { return act() }
		s.loops[0].Place = func(string, string) error { return act() }
		s.loops[0].Read = func() (boardview.Snapshot, error) {
			if now == checked {
				return s.snap, nil
			}
			s.snap.Entries = append(slices.Clone(s.snap.Entries), c.after...)
			return s.snap, c.unread
		}
		s.expect(c.name, s.post(requestPath, c.body, nil), c.code, c.word)
	}
}

func TestAStoppedLoopShowsAPlacedRequestAtOnce(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	config := filepath.Join(root, "a", "config.yaml")
	body := "reports-dir: " + filepath.Join(root, "a") + "\nproject-dir: " + root + "\n"
	writeFile(t, config, body)
	given, err := settings.Read(config)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, settings.Pinned(given.Loop), body)
	line, err := recordfile.EncodeLine(domain.NewLoopStartedEntry(1, "go-2", "digest", 1))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, settings.Record(given.Loop), string(line)+"\n")
	s := newSite(t)
	finder := &source.Finder{Configs: []string{config}, Log: io.Discard}
	s.server.Loops = finder.List
	query := "?loop=" + finder.List()[0].Loop.Key
	queued := func() []boardview.Queued { return s.server.Board().Loops[0].View.Queued }
	if len(queued()) != 0 {
		t.Fatal("置く前から並んでいる")
	}
	s.expect("置く", s.post(requestPath+query, `{"title":"題"}`, nil), 200, recorded)
	list := queued()
	if len(list) != 1 || list[0].Title != "題" {
		t.Fatalf("置いた要求が板に出ない %+v", list)
	}
	s.expect("取り消す", s.post(requestPath+query, `{"cancel":"`+list[0].Name+`"}`, nil), 200, recorded)
	if len(queued()) != 0 {
		t.Fatal("取り消した要求が残る")
	}
}
