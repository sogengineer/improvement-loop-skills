//declscope:core

package boardhttp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/interface/runnercli"
)

const (
	testHost  = "127.0.0.1:8777"
	firstKey  = "aaaaaaaaaaaa"
	secondKey = "bbbbbbbbbbbb"
)

type site struct {
	t      *testing.T
	server *Server
	guard  guard
	calls  [][]string
	code   int
	snap   boardview.Snapshot
	unread error
	loops  []boardview.LoopSource
}

// WHY: 1つ目のループは答え待ちのレーンを持ち、ランナーが落ちている。どの操作も守りだけで断られるようにする
func newSite(t *testing.T) *site {
	t.Helper()
	g, err := newGuard(local(8777))
	if err != nil {
		t.Fatal(err)
	}
	s := &site{t: t, guard: g}
	run := domain.NewRun(domain.StepIntake, domain.NewTarget("", ""), 1)
	ended, err := domain.NewJudgedEntry(domain.NewStamp(3, 1, "r1", 1), run, domain.GateAsk, false, `{}`)
	if err != nil {
		t.Fatal(err)
	}
	s.snap.Entries = []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "digest", 1), domain.NewIssuedEntry(domain.NewStamp(2, 1, "r1", 1), run, 100), ended}
	dir := t.TempDir()
	for name, body := range map[string]string{"secret": "s", "screen/index.html": "<head></head>", "screen/assets/a.js": "1"} {
		path := filepath.Join(dir, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(body), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(dir, "secret"), filepath.Join(dir, "screen", "leak")); err != nil {
		t.Fatal(err)
	}
	s.loops = []boardview.LoopSource{
		{Loop: boardview.Loop{Key: firstKey}, Config: "/l/c.yaml", Read: func() (boardview.Snapshot, error) { return s.snap, s.unread }},
		{Loop: boardview.Loop{Key: secondKey}, Config: "/m/c.yaml", Read: func() (boardview.Snapshot, error) { return boardview.Snapshot{}, errors.New("別の版") }}}
	s.server = &Server{Loops: func() []boardview.LoopSource { return s.loops },
		Screen: filepath.Join(dir, "screen"), Now: func() domain.Instant { return 10 }, Log: io.Discard,
		Run: func(args ...string) int { s.calls = append(s.calls, args); return s.code }}
	return s
}

func bodies() map[string]string {
	return map[string]string{answerPath: `{"lane":"r1","question":"q","choice":"c","text":"-x","at":3}`, instructPath: `{"instruction":"retry","lane":"r1","at":3}`, restartPath: `{}`}
}

func (s *site) post(path, body string, change func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	if r.URL.RawQuery == "" {
		r.URL.RawQuery = "loop=" + firstKey
	}
	r.Host = testHost
	r.Header.Set("Origin", "http://"+testHost)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(tokenHeader, s.guard.token)
	if change != nil {
		change(r)
	}
	return s.serve(r)
}

func (s *site) get(path string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.URL.Path, r.URL.RawQuery, _ = strings.Cut(path, "?")
	r.Host = testHost
	return s.serve(r)
}

func (s *site) serve(r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.server.handler(s.guard)(w, r)
	return w
}

func (s *site) expect(what string, w *httptest.ResponseRecorder, code int, word string) {
	s.t.Helper()
	var reply struct{ Result string }
	if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil || w.Code != code || reply.Result != word {
		s.t.Errorf("%s: %d %s（%d %s のはず）", what, w.Code, w.Body, code, word)
	}
}

func TestAnyMissingGuardNeverWrites(t *testing.T) {
	header := func(name string, values ...string) func(*http.Request) {
		return func(r *http.Request) { r.Header[http.CanonicalHeaderKey(name)] = values }
	}
	s := newSite(t)
	for _, c := range []struct {
		name   string
		code   int
		change func(*http.Request)
	}{
		{"Host が違う", 403, func(r *http.Request) {
			r.Host = "evil.example:8777"
			r.Header.Set("Origin", "http://evil.example:8777")
		}},
		{"Host の番号が違う", 403, func(r *http.Request) { r.Host = "127.0.0.1:1"; r.Header.Set("Origin", "http://127.0.0.1:1") }},
		{"Host が無い", 403, func(r *http.Request) { r.Host = "" }},
		{"Origin が無い", 403, header("Origin")},
		{"Origin が2つ", 403, header("Origin", "http://"+testHost, "http://"+testHost)},
		{"Origin が違う", 403, header("Origin", "http://evil.example")},
		{"Origin が https", 403, header("Origin", "https://"+testHost)},
		{"Origin が null", 403, header("Origin", "null")},
		{"別のサイトから", 403, header("Sec-Fetch-Site", "cross-site")},
		{"同じ機械の別の番号から", 403, header("Sec-Fetch-Site", "same-site")},
		{"合言葉が無い", 403, header(tokenHeader)},
		{"合言葉が空", 403, header(tokenHeader, "")},
		{"合言葉が違う", 403, header(tokenHeader, strings.Repeat("0", 64))},
		{"合言葉が2つ", 403, header(tokenHeader, s.guard.token, s.guard.token)},
		{"JSON でない", 415, header("Content-Type", "text/plain")},
		{"種類が無い", 415, header("Content-Type")},
		{"長さが無い", 400, func(r *http.Request) { r.ContentLength = -1 }},
		{"大きすぎる", 413, func(r *http.Request) { r.ContentLength = bodyLimit + 1 }},
		{"URL が長い", 414, func(r *http.Request) { r.RequestURI += "?" + strings.Repeat("a", urlLimit) }},
		{"無いループ", 404, func(r *http.Request) { r.URL.RawQuery = "loop=9" }},
		{"GET で書く", 405, func(r *http.Request) { r.Method = http.MethodGet }},
	} {
		for path, body := range bodies() {
			s.expect(c.name+" "+path, s.post(path, body, c.change), c.code, refused)
		}
	}
	for path, list := range map[string][]string{
		answerPath: {``, `[]`, `{"lane":"r1","question":"q","at":3}`, `{"lane":"r1","question":"q","choice":"c"}`, `{"lane":"r1","question":"q","choice":"c","at":3,"more":1}`,
			`{"lane":"r1","question":"q","choice":"c","at":3,"text":"` + strings.Repeat("字", textLimit+1) + `"}`, bodies()[answerPath] + `{}`},
		instructPath: {`{"instruction":"resume","lane":"r1","at":3}`, `{"instruction":"retry","lane":"","at":3}`, `{"instruction":"retry","lane":"r1"}`,
			`{"instruction":"halt","lane":"r1"}`, `{"instruction":"halt","lane":"","at":3}`, `{"instruction":"--config=/x","lane":"r1","at":3}`},
		restartPath: {``, `{"bin":"/tmp/x"}`},
	} {
		for _, body := range list {
			s.expect(path+" "+body[:min(len(body), 60)], s.post(path, body, nil), 400, refused)
		}
	}
	if len(s.calls) != 0 {
		t.Fatalf("断った要求で書く関数が呼ばれた: %v", s.calls)
	}
}

func TestAcceptedOrdersCallTheOwnCommand(t *testing.T) {
	for path, want := range map[string][]string{
		answerPath:   {"answer", "--config=/l/c.yaml", "--lane=r1", "--question=q", "--choice=c", "--text=-x"},
		instructPath: {"runner", "instruct", "--config=/l/c.yaml", "--lane=r1", "retry"},
		restartPath:  {"runner", "resume", "--config=/l/c.yaml"},
	} {
		s := newSite(t)
		s.expect(path, s.post(path, bodies()[path], func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-origin") }), 200, recorded)
		if len(s.calls) != 1 || !slices.Equal(s.calls[0], want) {
			t.Errorf("%s: 子のコマンド %v（%v のはず）", path, s.calls, want)
		}
		s.code = 1
		s.expect(path+" 書けない", s.post(path, bodies()[path], nil), 500, failed)
		s.snap = boardview.Snapshot{Entries: s.snap.Entries[:1], Held: true}
		s.expect(path+" 番が無い", s.post(path, bodies()[path], nil), 409, gone)
	}
	s := newSite(t)
	s.expect("止める", s.post(instructPath, `{"instruction":"halt","lane":""}`, nil), 200, recorded)
	if !slices.Equal(s.calls[0], []string{"runner", "instruct", "--config=/l/c.yaml", "halt"}) {
		t.Errorf("止める: %v", s.calls)
	}
}

func TestAnOldScreenNeverWritesToTheNextTurnOfTheSameLane(t *testing.T) {
	s := newSite(t)
	for path, body := range bodies() {
		if path != restartPath {
			s.expect("前の対応待ちへの "+path, s.post(path, strings.Replace(body, `"at":3`, `"at":2`, 1), nil), 409, gone)
		}
	}
	s.unread = errors.New("読めない")
	s.expect("読めない記録", s.post(answerPath, bodies()[answerPath], nil), 500, failed)
	if len(s.calls) != 0 {
		t.Fatalf("今の対応待ちでないのに書いた: %v", s.calls)
	}
}

func TestAnOrderReachesOnlyTheLoopNamedByItsKey(t *testing.T) {
	s := newSite(t)
	s.loops[1].Read = s.loops[0].Read
	for path, body := range bodies() {
		for _, query := range []string{"?loop=", "?loop=1", "?loop=2", "?loop=cccccccccccc", "?other=1"} {
			s.expect(path+query, s.post(path+query, body, nil), 404, refused)
		}
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		r.Host = testHost
		r.Header.Set("Origin", "http://"+testHost)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set(tokenHeader, s.guard.token)
		s.expect("loop の無い "+path, s.serve(r), 404, refused)
	}
	if len(s.calls) != 0 {
		t.Fatalf("届かないはず: %v", s.calls)
	}
	s.expect("2つ目", s.post(answerPath+"?loop="+secondKey, bodies()[answerPath], nil), 200, recorded)
	if len(s.calls) != 1 || !slices.Contains(s.calls[0], "--config=/m/c.yaml") {
		t.Fatalf("同じ名のレーンの別のループへ届いた: %v", s.calls)
	}
	inside := s.server.Run
	s.server.Run = func(args ...string) int {
		if slices.Contains(args, "--config=/l/c.yaml") {
			s.server.Run = inside
			s.expect("別のループの再開", s.post(restartPath+"?loop="+secondKey, `{}`, nil), 200, recorded)
		}
		return inside(args...)
	}
	s.expect("1つ目の再開", s.post(restartPath, `{}`, nil), 200, recorded)
}

func TestRestartIsOneAtATimeAndOnlyWhenTheRunnerCanResume(t *testing.T) {
	s := newSite(t)
	inside := s.server.Run
	s.server.Run = func(args ...string) int {
		s.expect("実行中の2つ目", s.post(restartPath, `{}`, nil), 409, busy)
		return inside(args...)
	}
	s.expect("1つ目", s.post(restartPath, `{}`, nil), 200, recorded)
	s.server.Run, s.code = inside, runnercli.ExitResumeNotStarted
	s.expect("起きない", s.post(restartPath, `{}`, nil), 500, notStarted)
	s.calls, s.snap.Held = nil, true
	s.expect("動いている", s.post(restartPath, `{}`, nil), 409, gone)
	s.unread = errors.New("読めない")
	s.expect("読めない記録", s.post(restartPath, `{}`, nil), 500, failed)
	if len(s.calls) != 0 {
		t.Fatalf("再開できないのに起こした: %v", s.calls)
	}
}

func TestPagesAreServedOnlyFromTheScreenFolder(t *testing.T) {
	s := newSite(t)
	for _, path := range []string{"/", "/index.html"} {
		w := s.get(path)
		if w.Code != 200 || w.Body.String() != `<head><meta name="loop-board-answer" content="`+s.guard.token+`"></head>` || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %s %v", path, w.Code, w.Body, w.Header())
		}
	}
	w := s.get("/assets/a.js")
	if w.Code != 200 || w.Body.String() != "1" || !strings.Contains(w.Header().Get("Content-Type"), "javascript") {
		t.Errorf("組み立てた物: %d %v", w.Code, w.Header())
	}
	for _, path := range []string{"/leak", "/../secret", "/assets", "/none", "/assets/../../secret"} {
		s.expect(path, s.get(path), 404, refused)
	}
	for _, path := range []string{"/board.json", "/board.json?loop=" + secondKey, "/board.json?loop=9"} {
		w = s.get(path)
		var board boardview.Board
		if err := json.Unmarshal(w.Body.Bytes(), &board); err != nil || w.Code != 200 || board.Schema != 2 || len(board.Loops) != 2 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s 画面のデータ: %d %v %s", path, w.Code, err, w.Body)
		}
		if board.Loops[0].View == nil || board.Loops[1].View != nil || board.Loops[1].Key != secondKey {
			t.Fatalf("%s 読めないループは view が null: %s", path, w.Body)
		}
	}
	for _, path := range []string{"/", "/index.html", "/assets/a.js", "/board.json", "/none"} {
		head := s.get(path).Header()
		for name, want := range map[string]string{"Content-Security-Policy": contentPolicy, "X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer"} {
			if got := head.Get(name); got != want {
				t.Errorf("%s の頭 %s が %q", path, name, got)
			}
		}
	}
	s.loops = nil
	if w = s.get("/board.json"); w.Code != 200 || !strings.Contains(w.Body.String(), `"loops":[]`) {
		t.Errorf("ループが無い: %d %s", w.Code, w.Body)
	}
	w = s.post("/board.json", `{}`, nil)
	if w.Code != 405 || w.Header().Get("Allow") != "GET, HEAD" {
		t.Errorf("GET だけの口に POST: %d %v", w.Code, w.Header())
	}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Host = "evil.example"
	s.expect("ほかの Host で画面", s.serve(r), 403, refused)
}

func TestListensOnlyOnThisMachineAndStopsWithTheContext(t *testing.T) {
	if s := newSite(t); s.server.web(s.server.handler(s.guard)).ReadTimeout != 30*time.Second {
		t.Fatal("送りかけの要求を30秒で切らない")
	}
	ln, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	if host, _, err := net.SplitHostPort(ln.Addr().String()); err != nil || host != "127.0.0.1" {
		t.Fatalf("待ち受ける番地 %s", ln.Addr())
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var g errgroup.Group
	g.Go(func() error { return newSite(t).server.Serve(ctx, ln) })
	conn, err := net.Dial("tcp4", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = conn.Close() // WHY: 試験の終わりに閉じるだけ
	}()
	if _, err := fmt.Fprintf(conn, "GET / HTTP/1.1\r\nHost: %s\r\nHost: evil.example\r\n\r\n", ln.Addr()); err != nil {
		t.Fatal(err)
	}
	if line, err := bufio.NewReader(conn).ReadString('\n'); err != nil || !strings.Contains(line, "400") {
		t.Fatalf("Host が2つの要求: %q %v", line, err)
	}
	cancel()
	if err := g.Wait(); err != nil {
		t.Fatal(err)
	}
}
