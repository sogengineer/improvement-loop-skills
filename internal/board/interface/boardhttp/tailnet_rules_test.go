//declscope:core

package boardhttp

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sync/errgroup"
	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/board/application/pullflow"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

const (
	tailHost   = "mac.example.ts.net"
	tailOrigin = "https://" + tailHost
	placeBody  = `{"title":"題","body":""}`
)

func tailName(t *testing.T, given string) TailnetName {
	t.Helper()
	name, err := NewTailnetName(given)
	if err != nil {
		t.Fatal(err)
	}
	return name
}

// WHY: 守りの関数を通さず欄を足すだけにして、起動の引数で名前を指定した形を作る
func tailSite(t *testing.T, s *site, hosts ...string) *site {
	t.Helper()
	for _, host := range hosts {
		s.guard.access.Names = append(s.guard.access.Names, tailName(t, host))
	}
	return s
}

func fromName(host string) func(*http.Request) {
	return func(r *http.Request) {
		r.Host = host
		r.Header.Set("Origin", "https://"+host)
	}
}

func TestOnlyAFullTailnetNameIsTaken(t *testing.T) {
	long := strings.Repeat("a", 63)
	for _, given := range []string{tailHost, tailHost + ":8443", tailHost + ":1", tailHost + ":65535", "a-1.tail0.ts.net", "a.b.c.ts.net", long + ".t.ts.net"} {
		if name, err := NewTailnetName(given); err != nil || name.URL() != "https://"+given+"/" {
			t.Errorf("%q: %v %q", given, err, name.URL())
		}
	}
	for _, given := range []string{
		"", tailOrigin, tailHost + "/", tailHost + "/a", "*", "*.example.ts.net", "100.64.0.1", "::1", "mac", "mac.ts.net", "ts.net",
		"MAC.example.ts.net", "mac.Example.ts.net", tailHost + ".", tailHost + ":443", tailHost + ":0", tailHost + ":65536", tailHost + ":08443",
		tailHost + ":", " " + tailHost, tailHost + " ", tailHost + "\n", "-mac.example.ts.net", "mac-.example.ts.net", "mac..ts.net",
		"mac.example.ts.net.evil.example", "mac.example.tsxnet", "a" + long + ".t.ts.net", strings.Repeat(long+".", 4) + "ts.net",
	} {
		_, err := NewTailnetName(given)
		if err == nil {
			t.Errorf("%q を断らない", given)
			continue
		}
		said := message.FromError(err)
		for language, example := range map[message.Language]string{message.Japanese: "例: " + tailHost, message.English: "e.g. " + tailHost} {
			if !strings.Contains(said.In(language), example) {
				t.Errorf("%q: %s の文に例が無い: %s", given, language, said.In(language))
			}
		}
	}
}

// WHY: 期待は守りの関数でなくこの表から作る。同じ関数から作ると、守りが緩んでも試験が一緒に緩む
func TestOnlyTheListedPairsOfHostAndOriginWrite(t *testing.T) {
	allowed := map[string]string{testHost: "http://" + testHost, "localhost:8777": "http://localhost:8777"}
	named := map[string]string{tailHost: tailOrigin}
	hosts := []string{testHost, "localhost:8777", tailHost, tailHost + ":8443", "mac.example.ts.net.evil.example", "evil.mac.example.ts.net",
		"other.example.ts.net", "127.0.0.1:1", "evil.example", ""}
	origins := append(make([]string, 0, 2*len(hosts)+2), "null", "")
	for _, host := range hosts {
		origins = append(origins, "http://"+host, "https://"+host)
	}
	rapid.Check(t, func(r *rapid.T) {
		s := newSite(t)
		names := rapid.Bool().Draw(r, "names")
		if names {
			tailSite(t, s, tailHost)
		}
		host := rapid.SampledFrom(hosts).Draw(r, "host")
		origin := rapid.SampledFrom(origins).Draw(r, "origin")
		if rapid.Bool().Draw(r, "paired") {
			origin = rapid.SampledFrom([]string{"http://", "https://"}).Draw(r, "scheme") + host
		}
		token := rapid.SampledFrom([]string{s.guard.token, "", strings.Repeat("0", 64)}).Draw(r, "token")
		site := rapid.SampledFrom([]string{"", "same-origin", "same-site", "cross-site"}).Draw(r, "site")
		w := s.post(restartPath, `{}`, func(req *http.Request) {
			req.Host = host
			req.Header.Set("Origin", origin)
			req.Header.Set(tokenHeader, token)
			if site != "" {
				req.Header.Set("Sec-Fetch-Site", site)
			}
		})
		want, known := allowed[host]
		if names && !known {
			want, known = named[host]
		}
		pass := known && origin == want && token == s.guard.token && (site == "" || site == "same-origin")
		code := http.StatusForbidden
		if pass {
			code = http.StatusOK
		}
		if w.Code != code || (len(s.calls) == 1) != pass {
			r.Fatalf("%d（%d のはず） 書いた %v", w.Code, code, s.calls)
		}
	})
}

func TestTypeAndLengthAreCheckedForBothKindsOfName(t *testing.T) {
	s := tailSite(t, newSite(t), tailHost)
	for _, host := range []string{testHost, tailHost} {
		scheme := map[string]string{testHost: "http://", tailHost: "https://"}[host]
		for _, c := range []struct {
			name   string
			code   int
			change func(*http.Request)
		}{
			{"JSON でない", 415, func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }},
			{"長さが無い", 400, func(r *http.Request) { r.ContentLength = -1 }},
			{"大きすぎる", 413, func(r *http.Request) { r.ContentLength = bodyLimit + 1 }},
			{"Origin が無い", 403, func(r *http.Request) { r.Header.Del("Origin") }},
		} {
			s.expect(host+" "+c.name, s.post(restartPath, `{}`, func(r *http.Request) {
				r.Host = host
				r.Header.Set("Origin", scheme+host)
				c.change(r)
			}), c.code, refused)
		}
	}
	if len(s.calls) != 0 {
		t.Fatalf("断った要求で書いた: %v", s.calls)
	}
}

func writeSpies(t *testing.T, s *site) {
	for i := range s.loops {
		s.loops[i].Place = func(string, string) error { t.Error("Place を呼んだ"); return nil }
		s.loops[i].Cancel = func(string) error { t.Error("Cancel を呼んだ"); return nil }
		s.loops[i].Loop.Talks = true
		s.loops[i].Talk = func(context.Context, []byte) ([]byte, error) { t.Error("会話を起こした"); return nil, nil }
	}
}

func orders() map[string]string {
	out := bodies()
	out[steerPath], out[requestPath], out[talkPath] = steerBody, placeBody, talkBody
	return out
}

func TestForeignWritesLeaveNothingBehind(t *testing.T) {
	old := newSite(t).guard.token
	s := tailSite(t, newSite(t), tailHost)
	writeSpies(t, s)
	for name, change := range map[string]func(*http.Request){
		"別のサイト": func(r *http.Request) {
			fromName(tailHost)(r)
			r.Header.Set("Origin", "https://evil.example")
			r.Header.Set("Sec-Fetch-Site", "cross-site")
		},
		"指定していない名前": fromName("other.example.ts.net"),
		"番号だけ違う名前":  fromName(tailHost + ":8443"),
		"頭に含む別の名前":  fromName(tailHost + ".evil.example"),
		"末尾に含む別の名前": fromName("evil" + tailHost),
		"DNS の付け替え": fromName("rebind.example:8777"),
		"合言葉なし": func(r *http.Request) {
			fromName(tailHost)(r)
			r.Header.Del(tokenHeader)
		},
		"起こし直す前の合言葉": func(r *http.Request) {
			fromName(tailHost)(r)
			r.Header.Set(tokenHeader, old)
		},
	} {
		for path, body := range orders() {
			s.expect(name+" "+path, s.post(path, body, change), 403, refused)
		}
	}
	if len(s.calls) != 0 {
		t.Fatalf("断った要求で書いた: %v", s.calls)
	}
}

func TestAnUnlistedHostReadsNothing(t *testing.T) {
	s := tailSite(t, newSite(t), tailHost)
	for _, host := range []string{"other.example.ts.net", tailHost + ":8443", tailHost + ".evil.example", "evil.example", ""} {
		for _, path := range []string{"/", "/index.html", "/assets/a.js", "/board.json", "/pulls.json", themePath, themePullsPath, conflictPath} {
			r := httptest.NewRequest(http.MethodGet, path, nil)
			r.Host = host
			s.expect(host+" "+path, s.serve(r), 403, refused)
		}
	}
}

// WHY: 断りと許しの両方で、中継が足すヘッダーが結果を動かさないことを見る
func TestForwardedAndIdentityHeadersDecideNothing(t *testing.T) {
	headers := []string{"X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "Tailscale-User-Login", "Tailscale-User-Name", "Tailscale-User-Profile-Pic"}
	values := rapid.SampledFrom([]string{"", "https", "http", tailHost, testHost, "evil.example", "owner@example.com", "127.0.0.1"})
	s := tailSite(t, newSite(t), tailHost)
	rapid.Check(t, func(r *rapid.T) {
		host := rapid.SampledFrom([]string{testHost, tailHost, "evil.example"}).Draw(r, "host")
		origin := rapid.SampledFrom([]string{"http://", "https://"}).Draw(r, "scheme") + host
		set := func(req *http.Request) {
			req.Host = host
			req.Header.Set("Origin", origin)
		}
		plain := s.post(restartPath, `{}`, set)
		forged := s.post(restartPath, `{}`, func(req *http.Request) {
			set(req)
			for _, name := range headers {
				if rapid.Bool().Draw(r, name) {
					req.Header.Set(name, values.Draw(r, name+" の値"))
				}
			}
		})
		if plain.Code != forged.Code || plain.Body.String() != forged.Body.String() {
			r.Fatalf("ヘッダーで結果が変わる: %d %d", plain.Code, forged.Code)
		}
	})
}

func TestAFunnelRequestIsRefusedEverywhereOnceANameIsGiven(t *testing.T) {
	s := tailSite(t, newSite(t), tailHost)
	writeSpies(t, s)
	s.server.Flow, s.server.Open = &pullflow.Flow{}, func(string) error { t.Error("開いた"); return nil }
	reads := []string{"/", "/index.html", "/assets/a.js", "/board.json", "/pulls.json", themePath, themePullsPath, conflictPath}
	writes := orders()
	writes[pullPath], writes[mergePath], writes[settingsPath], writes[openPath] = `{}`, `{}`, `{}`, `{}`
	// WHY: Origin が組に合わないと Funnel を見なくても断られ、試験が緩みに気づけない
	for host, scheme := range map[string]string{testHost: "http://", tailHost: "https://"} {
		for _, value := range []string{"", "?1"} {
			funnel := func(r *http.Request) {
				r.Host = host
				r.Header.Set("Origin", scheme+host)
				r.Header["Tailscale-Funnel-Request"] = []string{value}
			}
			for _, path := range reads {
				r := httptest.NewRequest(http.MethodGet, path, nil)
				funnel(r)
				s.expect(host+" "+path, s.serve(r), 403, refused)
			}
			for path, body := range writes {
				s.expect(host+" "+path, s.post(path, body, funnel), 403, refused)
			}
		}
	}
	if len(s.calls) != 0 {
		t.Fatalf("Funnel の要求で書いた: %v", s.calls)
	}
	plain := newSite(t)
	r := httptest.NewRequest(http.MethodGet, "/board.json", nil)
	r.Host = testHost
	r.Header.Set("Tailscale-Funnel-Request", "?1")
	if w := plain.serve(r); w.Code != 200 {
		t.Fatalf("名前を指定しない起動の受け方が変わった: %d", w.Code)
	}
}

// WHY: 手元の名から送ったときと並べないと、指定した名前だけ違う結果になっても気づけない
func TestEveryOrderFromTheNameIsTakenAsFromThisMachine(t *testing.T) {
	type outcome struct {
		code   int
		body   string
		writes []string
	}
	send := func(path, body string, change func(*http.Request)) outcome {
		s := tailSite(t, steerSite(t, themeRecord(t)), tailHost)
		var writes []string
		for i := range s.loops {
			s.loops[i].Read = s.loops[0].Read
			s.loops[i].Place = func(title, body string) error { writes = append(writes, "place "+title+body); return nil }
			s.loops[i].Loop.Talks = true
			s.loops[i].Talk = func(context.Context, []byte) ([]byte, error) {
				writes = append(writes, "talk")
				return []byte(talkReply), nil
			}
		}
		switch path {
		case steerPath, talkPath:
		case requestPath:
			s.snap = boardview.Snapshot{Held: true}
		default:
			s.snap = newSite(t).snap
		}
		w := s.post(path, body, change)
		for _, call := range s.calls {
			writes = append(writes, strings.Join(call, " "))
		}
		return outcome{w.Code, w.Body.String(), writes}
	}
	for path, body := range orders() {
		here, there := send(path, body, nil), send(path, body, fromName(tailHost))
		if here.code != 200 || len(here.writes) != 1 || here.code != there.code || here.body != there.body || !slices.Equal(here.writes, there.writes) {
			t.Errorf("%s: 手元 %+v 指定した名前 %+v", path, here, there)
		}
	}
}

func TestTheNameNeverOpensTheWritesOfTheApp(t *testing.T) {
	s := tailSite(t, newSite(t), tailHost)
	s.server.SetApprove = func(string, string) error { t.Error("設定を書いた"); return nil }
	for _, path := range []string{pullPath, mergePath, settingsPath} {
		if w := s.post(path, `{}`, fromName(tailHost)); w.Code == 200 || w.Code == 202 {
			t.Errorf("%s: %d %s", path, w.Code, w.Body)
		}
	}
	if len(s.calls) != 0 {
		t.Fatalf("書いた: %v", s.calls)
	}
}

// WHY: tailscale serve は元の Host を残して手元の番地へ http で渡す。同じ書き換えを通して確かめる
func TestAScreenBehindAProxyLikeServeCanAnswer(t *testing.T) {
	s := newSite(t)
	ln, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var g errgroup.Group
	g.Go(func() error { return s.server.Serve(ctx, ln, tailName(t, tailHost)) })
	t.Cleanup(func() {
		cancel()
		if err := g.Wait(); err != nil {
			t.Error(err)
		}
	})
	proxy := httptest.NewTLSServer(&httputil.ReverseProxy{Rewrite: func(p *httputil.ProxyRequest) {
		p.SetURL(&url.URL{Scheme: "http", Host: ln.Addr().String()})
		p.Out.Host = p.In.Host
		p.SetXForwarded()
		p.Out.Header.Set("Tailscale-User-Login", "owner@example.com")
		p.Out.Header.Set("Tailscale-User-Name", "Owner")
	}})
	t.Cleanup(proxy.Close)
	client := proxy.Client()
	call := func(method, path, body, token string) (int, string) {
		t.Helper()
		r, err := http.NewRequestWithContext(ctx, method, proxy.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		r.Host = tailHost
		if token != "" {
			r.Header.Set("Origin", tailOrigin)
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Sec-Fetch-Site", "same-origin")
			r.Header.Set(tokenHeader, token)
		}
		res, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			_ = res.Body.Close() // WHY: 読み切った後に閉じるだけ
		}()
		raw, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return res.StatusCode, string(raw)
	}
	code, page := call(http.MethodGet, "/", "", "")
	_, after, found := strings.Cut(page, `<meta name="loop-board-answer" content="`)
	token, _, _ := strings.Cut(after, `"`)
	if code != 200 || !found || token == "" {
		t.Fatalf("画面: %d %s", code, page)
	}
	code, reply := call(http.MethodPost, answerPath+"?loop="+firstKey, bodies()[answerPath], token)
	if code != 200 || reply != `{"result":"recorded"}` || len(s.calls) != 1 || s.calls[0][0] != "answer" {
		t.Fatalf("答え: %d %s %v", code, reply, s.calls)
	}
}
