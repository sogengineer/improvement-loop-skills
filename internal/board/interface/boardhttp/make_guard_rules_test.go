//declscope:core

package boardhttp

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/makework"
)

func makeBodies() []string {
	return []string{`{"act":"ask","lane":"r1/乙","number":8,"order":{}}`, `{"act":"remake","lane":"r1/乙","number":8,"id":"x","order":{}}`,
		`{"act":"continue","lane":"r1/乙","number":8,"id":"x"}`, `{"act":"stop","id":"x"}`, `{"act":"drop","id":"x"}`, `{"act":"voices"}`,
		`{"act":"sample","speaker":"3","speed":1}`}
}

var makeReadURLs = []string{makeStatusPath, makeFilePath + "?id=x", makeVoicePath + "?speaker=3&speed=1"}

// WHY: 守りを越えたかは、作る側を組み立てたかで見る。組み立てなければ何も始まらない
func guardedMake(t *testing.T) *site {
	t.Helper()
	s := newSite(t)
	s.server.Studio = func() (*makework.Studio, error) {
		t.Error("断る要求で作る側を組み立てた")
		return nil, http.ErrAbortHandler
	}
	return s
}

func TestForeignRequestsNeverReachTheVideoDoors(t *testing.T) {
	s := tailSite(t, guardedMake(t), tailHost)
	posts := map[string]func(*http.Request){
		"違う Host": func(r *http.Request) {
			r.Host = "evil.example"
			r.Header.Set("Origin", "http://evil.example")
		},
		"違う Origin": setHeader("Origin", "http://evil.example"),
		"合言葉なし":     setHeader(tokenHeader),
		"Funnel": func(r *http.Request) {
			fromName(tailHost)(r)
			r.Header["Tailscale-Funnel-Request"] = []string{"?1"}
		},
	}
	for name, change := range posts {
		for _, body := range makeBodies() {
			s.expect(name+" "+body, s.post(makePath, body, change), 403, refused)
		}
	}
	reads := map[string]func(*http.Request){
		"違う Host":   func(r *http.Request) { r.Host = "evil.example" },
		"違う Origin": setHeader("Origin", "http://evil.example"),
		"別のサイトから":   setHeader("Sec-Fetch-Site", "cross-site"),
		"別の番号から":    setHeader("Sec-Fetch-Site", "same-site"),
		"Funnel": func(r *http.Request) {
			r.Host = tailHost
			r.Header["Tailscale-Funnel-Request"] = []string{"?1"}
		},
	}
	for name, change := range reads {
		for _, path := range makeReadURLs {
			r := httptest.NewRequest(http.MethodGet, path, nil)
			r.Host = testHost
			change(r)
			s.expect(name+" "+path, s.serve(r), 403, refused)
		}
	}
}

func TestTheBrowserNeverGetsTheAttachDoor(t *testing.T) {
	s := guardedMake(t)
	s.expect("付ける口", s.post(videoPath, `{"lane":"r1/乙","act":"choose-made","number":8,"id":"x"}`, nil), 405, refused)
}

func TestUnknownFieldsAndOldIDsChangeNothing(t *testing.T) {
	for _, name := range []string{"XDG_STATE_HOME", "XDG_CACHE_HOME", "XDG_CONFIG_HOME", "CLAUDE_CONFIG_DIR"} {
		t.Setenv(name, t.TempDir())
	}
	t.Setenv("TTS_URL", "http://127.0.0.1:1")
	s, _ := pullSite(t, loopOn("a", "owner/one"))
	s.server.Studio = func() (*makework.Studio, error) { return makework.NewStudio("/usr/bin/false") }
	post := func(body string) *httptest.ResponseRecorder { return s.post(makePath+"?loop=a", body, nil) }
	for _, body := range []string{
		`{"act":"ask","lane":"r1/乙","number":8,"order":{},"path":"/etc/hosts"}`,
		`{"act":"voices","command":["sh"]}`,
		`{"act":"sample","speaker":"3","speed":1,"url":"http://evil.example"}`,
		`{"act":"ask","lane":"r1/乙","number":8,"order":{"film_dir":"/tmp"}}`,
		`{"act":"ask","lane":"r1/乙","number":8}`,
		`{"act":"steal"}`,
	} {
		s.expect(body, post(body), 400, refused)
	}
	s.expect("声の一覧が無いときのサンプル", post(`{"act":"sample","speaker":"3","speed":1}`), 200, samplePending)
	for _, body := range []string{
		`{"act":"stop","id":"old"}`, `{"act":"drop","id":"old"}`, `{"act":"drop","id":""}`,
		`{"act":"continue","lane":"r1/乙","number":8,"id":"old"}`, `{"act":"remake","lane":"r1/乙","number":8,"id":"old","order":{}}`,
	} {
		s.expect(body, post(body), 409, "stale")
	}
}
