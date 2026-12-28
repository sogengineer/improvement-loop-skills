//declscope:core

package boardhttp

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardalert"
)

const appHost = "localhost"

type appSite struct {
	*site
	handler http.Handler
	token   string
}

func newAppSite(t *testing.T) *appSite {
	t.Helper()
	s := &appSite{site: newSite(t)}
	s.open(t)
	return s
}

func (s *appSite) open(t *testing.T) {
	t.Helper()
	handler, err := s.server.Handler(Access{Scheme: "wails", Hosts: []string{appHost}, Embedded: true})
	if err != nil {
		t.Fatal(err)
	}
	s.handler = handler
	page := s.ask(http.MethodGet, "/index.html", "", nil).Body.String()
	_, after, _ := strings.Cut(page, `name="loop-board-answer" content="`)
	s.token, _, _ = strings.Cut(after, `"`)
}

// WHY: アプリの窓は POST に Origin も長さも付けないので、その形を素の要求にする
func (s *appSite) ask(method, target, body string, change func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Host = appHost
	if method == http.MethodPost {
		r.ContentLength = -1
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set(tokenHeader, s.token)
	}
	if change != nil {
		change(r)
	}
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, r)
	return w
}

func (s *appSite) answer(body string, change func(*http.Request)) *httptest.ResponseRecorder {
	return s.ask(http.MethodPost, answerPath+"?loop="+firstKey, body, change)
}

func padded(length int) string {
	body := bodies()[answerPath]
	return body + strings.Repeat(" ", length-len(body))
}

func setHeader(name string, values ...string) func(*http.Request) {
	return func(r *http.Request) { r.Header[http.CanonicalHeaderKey(name)] = values }
}

func TestAppRefusesEverythingButTheTwoThingsTheWindowCannotSend(t *testing.T) {
	s := newAppSite(t)
	if len(s.token) != 2*tokenBytes {
		t.Fatalf("合言葉が埋まっていない: %q", s.token)
	}
	for _, c := range []struct {
		name   string
		code   int
		body   string
		change func(*http.Request)
	}{
		{"Host が番号つきの localhost", 403, "", func(r *http.Request) { r.Host = "localhost:8777" }},
		{"Host が 127.0.0.1", 403, "", func(r *http.Request) { r.Host = "127.0.0.1" }},
		{"Host が違う", 403, "", func(r *http.Request) { r.Host = "evil.example" }},
		{"Origin の組が違う", 403, "", setHeader("Origin", "http://"+appHost)},
		{"Origin が違う", 403, "", setHeader("Origin", "wails://evil.example")},
		{"Origin が null", 403, "", setHeader("Origin", "null")},
		{"Origin が空", 403, "", setHeader("Origin", "")},
		{"Origin が2つ", 403, "", setHeader("Origin", "wails://localhost", "wails://localhost")},
		{"別のサイトから", 403, "", setHeader("Sec-Fetch-Site", "cross-site")},
		{"合言葉が無い", 403, "", setHeader(tokenHeader)},
		{"合言葉が違う", 403, "", setHeader(tokenHeader, strings.Repeat("0", 2*tokenBytes))},
		{"ブラウザ版の合言葉", 403, "", setHeader(tokenHeader, s.guard.token)},
		{"JSON でない", 415, "", setHeader("Content-Type", "text/plain")},
		{"70KB の本文", 413, padded(70 * 1024), nil},
		{"長さなしで上限の1つ先", 413, padded(bodyLimit + 1), nil},
		{"長さを小さく偽った本文", 413, padded(bodyLimit + 1), func(r *http.Request) { r.ContentLength = 1 }},
		{"長さが上限の1つ先", 413, "", func(r *http.Request) { r.ContentLength = bodyLimit + 1 }},
	} {
		body := c.body
		if body == "" {
			body = bodies()[answerPath]
		}
		s.expect(c.name, s.answer(body, c.change), c.code, refused)
	}
	if len(s.calls) != 0 {
		t.Fatalf("断った要求で書く関数が呼ばれた: %v", s.calls)
	}
	s.expect("Origin も長さも無い", s.answer(bodies()[answerPath], nil), 200, recorded)
	s.expect("同じ Origin", s.answer(bodies()[answerPath], setHeader("Origin", "wails://localhost")), 200, recorded)
	s.expect("長さなしの上限ちょうど", s.answer(padded(bodyLimit), nil), 200, recorded)
	if len(s.calls) != 3 {
		t.Fatalf("通る要求が届かない: %v", s.calls)
	}
}

func TestAppBodyWithoutLengthIsLimitedByWhatWasRead(t *testing.T) {
	s := newAppSite(t)
	rapid.Check(t, func(r *rapid.T) {
		length := bodyLimit + rapid.IntRange(-200, 200).Draw(r, "over")
		want := http.StatusOK
		if length > bodyLimit {
			want = http.StatusRequestEntityTooLarge
		}
		if got := s.answer(padded(length), nil).Code; got != want {
			r.Fatalf("%d バイト: %d（%d のはず）", length, got, want)
		}
	})
}

func TestOnlyTheAppPageSaysItIsInTheApp(t *testing.T) {
	s := newAppSite(t)
	const host = `<meta name="loop-board-host" content="app">`
	if page := s.ask(http.MethodGet, "/", "", nil).Body.String(); !strings.Contains(page, host) || !strings.Contains(page, `content="`+s.token+`"`) {
		t.Errorf("アプリの画面: %s", page)
	}
	if page := s.get("/").Body.String(); strings.Contains(page, host) {
		t.Errorf("ブラウザ版の画面が、アプリの中だと伝えている: %s", page)
	}
	if w := s.ask(http.MethodGet, "/board.json", "", nil); w.Code != 200 {
		t.Errorf("読む口: %d %s", w.Code, w.Body)
	}
	before := s.token
	s.open(t)
	if s.token == before {
		t.Error("起こし直しても合言葉が同じ")
	}
}

func TestOpenWithoutAnOpenerLooksLikeAnyUnknownPath(t *testing.T) {
	s := newSite(t)
	app := newAppSite(t)
	const body = `{"url":"https://example.com/"}`
	for name, ask := range map[string]func(method, path string) *httptest.ResponseRecorder{
		"ブラウザ版": func(method, path string) *httptest.ResponseRecorder {
			return s.post(path, body, func(r *http.Request) { r.Method = method })
		},
		"アプリ": func(method, path string) *httptest.ResponseRecorder { return app.ask(method, path, body, nil) },
	} {
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut} {
			got, unknown := ask(method, openPath), ask(method, "/none")
			if got.Code != unknown.Code || got.Body.String() != unknown.Body.String() || got.Header().Get("Allow") != unknown.Header().Get("Allow") {
				t.Errorf("%s %s: %d %s（知らない道は %d %s）", name, method, got.Code, got.Body, unknown.Code, unknown.Body)
			}
		}
	}
}

func TestOpenPassesOnlyWebAddressesBehindTheSameGuard(t *testing.T) {
	s := newSite(t)
	var opened []string
	var broken error
	s.server.Open = func(url string) error {
		opened = append(opened, url)
		return broken
	}
	ask := func(url string, change func(*http.Request)) *httptest.ResponseRecorder {
		body, err := json.Marshal(map[string]string{"url": url})
		if err != nil {
			t.Fatal(err)
		}
		return s.post(openPath, string(body), change)
	}
	const page = "https://github.com/o/r/pull/1?a=1&b=2#c"
	for _, url := range []string{"", "file:///etc/passwd", "javascript:alert(1)", "data:text/html,x", "vscode://x/y", "https:example.com",
		"http://", "https:///path", "http://:80/", "//example.com/", "example.com", "http://a b/"} {
		s.expect(url, ask(url, nil), 400, refused)
	}
	for _, body := range []string{``, `[]`, `{"url":"https://example.com/","more":1}`, `{"url":"https://example.com/"}{}`} {
		s.expect(body, s.post(openPath, body, nil), 400, refused)
	}
	s.expect("合言葉が無い", ask(page, setHeader(tokenHeader)), 403, refused)
	s.expect("違う Origin", ask(page, setHeader("Origin", "http://evil.example")), 403, refused)
	s.expect("Origin が無い", ask(page, setHeader("Origin")), 403, refused)
	s.expect("長さが無い", ask(page, func(r *http.Request) { r.ContentLength = -1 }), 400, refused)
	s.expect("大きすぎる", ask(page, func(r *http.Request) { r.ContentLength = bodyLimit + 1 }), 413, refused)
	s.expect("GET で開く", ask(page, func(r *http.Request) { r.Method = http.MethodGet }), 405, refused)
	if len(opened) != 0 {
		t.Fatalf("断った要求で開いた: %v", opened)
	}
	s.expect("開く", ask(page, nil), 200, recorded)
	s.expect("http", ask("HTTP://127.0.0.1:1/x", nil), 200, recorded)
	if !slices.Equal(opened, []string{page, "http://127.0.0.1:1/x"}) {
		t.Fatalf("開いた先: %v", opened)
	}
	broken = errors.New("開けない")
	s.expect("開けない", ask(page, nil), 500, failed)

	app := newAppSite(t)
	app.server.Open = s.server.Open
	app.open(t)
	broken, opened = nil, nil
	const body = `{"url":"https://example.com/"}`
	app.expect("アプリから開く", app.ask(http.MethodPost, openPath, body, nil), 200, recorded)
	app.expect("アプリで合言葉が無い", app.ask(http.MethodPost, openPath, body, setHeader(tokenHeader)), 403, refused)
	app.expect("アプリで大きすぎる", app.ask(http.MethodPost, openPath, body+strings.Repeat(" ", bodyLimit), nil), 413, refused)
	if len(opened) != 1 {
		t.Fatalf("開いた先: %v", opened)
	}
}

func TestNoticeAddressesMatchTheSharedSamples(t *testing.T) {
	raw, err := os.ReadFile("../../../../skills/improvement-loop/board/test/fixtures/links.json")
	if err != nil {
		t.Fatal(err)
	}
	var samples []struct {
		Loop, Lane, Hash string
		Kind             boardalert.Kind
	}
	if err := json.Unmarshal(raw, &samples); err != nil || len(samples) == 0 {
		t.Fatalf("見本を読めない: %v", err)
	}
	for _, c := range samples {
		if got := boardalert.Hash(boardalert.Notice{Kind: c.Kind, Loop: c.Loop, Lane: c.Lane}); got != c.Hash {
			t.Errorf("%s %s %s: %s（%s のはず）", c.Kind, c.Loop, c.Lane, got, c.Hash)
		}
	}
}

func TestNoticesComeFromTheBoardThatIsServed(t *testing.T) {
	board := newSite(t).server.Board()
	turns := boardalert.Turns(board)
	got := make([]string, 0, len(turns))
	for _, n := range turns {
		got = append(got, string(n.Kind)+" "+n.Key+" "+n.Lane)
	}
	if want := []string{"stopped stopped ", "turn r1@3 round"}; !slices.Equal(got, want) || boardalert.Count(board) != len(want) {
		t.Fatalf("知らせる物: %q（%q のはず） 数 %d", got, want, boardalert.Count(board))
	}
}
