//declscope:core

package desktop

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sync/errgroup"

	"github.com/sogengineer/improvement-loop-skills/internal/board/interface/boardhttp"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

func TestTheFirstWindowOpensInTheGivenLanguage(t *testing.T) {
	screen := t.TempDir()
	if err := os.WriteFile(filepath.Join(screen, "index.html"), []byte("<head></head>"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, language := range []message.Language{message.Japanese, message.English} {
		handler, err := (&boardhttp.Server{Screen: screen, Log: io.Discard}).Handler(access(language))
		if err != nil {
			t.Fatal(err)
		}
		got := httptest.NewRecorder()
		handler.ServeHTTP(got, httptest.NewRequest(http.MethodGet, "wails://localhost/", nil))
		if want := `<meta name="loop-board-language" content="` + string(language) + `">`; !strings.Contains(got.Body.String(), want) {
			t.Fatalf("%d %s", got.Code, got.Body.String())
		}
	}
}

func TestGateHoldsOnlyReadsAndWritesUntilTheEnvironmentIsReady(t *testing.T) {
	served := 0
	handler := gate(make(chan struct{}), http.HandlerFunc(func(http.ResponseWriter, *http.Request) { served++ }))
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	send := func(method, path string) {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(method, path, nil).WithContext(gone))
	}
	for _, path := range []string{"/", "/index.html", "/assets/index.js"} {
		send(http.MethodGet, path)
	}
	if served != 3 {
		t.Fatalf("画面のファイルは待たせない: %d", served)
	}
	for _, path := range []string{"/board.json", "/theme.json?loop=k", "/pulls.json", "/pull.json", "/video.json?loop=k", "/make.json", "/make.mp4?id=x", "/make.wav?speaker=1&speed=1"} {
		send(http.MethodGet, path)
	}
	send(http.MethodPost, "/answer")
	if served != 3 {
		t.Fatalf("環境が取れる前に通した: %d", served)
	}
}

func TestGateLetsEverythingThroughOnceReady(t *testing.T) {
	served := 0
	ready := make(chan struct{})
	close(ready)
	handler := gate(ready, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { served++ }))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/board.json", nil))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/open", nil))
	if served != 2 {
		t.Fatalf("%d", served)
	}
}

func TestGateServesTheRequestsThatWaitedForTheEnvironment(t *testing.T) {
	const waiters = 2
	paths := [waiters]string{"/board.json", "/theme.json"}
	ready, served, begun := make(chan struct{}), make(chan string, waiters), make(chan struct{}, waiters)
	handler := gate(ready, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { served <- r.URL.Path }))
	var waiting errgroup.Group
	waiting.SetLimit(waiters)
	for _, path := range paths {
		waiting.Go(func() error {
			begun <- struct{}{}
			handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
			return nil
		})
	}
	for range paths {
		<-begun
	}
	if len(served) != 0 {
		t.Fatal("環境が取れる前に通した")
	}
	close(ready)
	if err := waiting.Wait(); err != nil || len(served) != waiters {
		t.Fatalf("待っていた要求のうち、返したのは %d件 %v", len(served), err)
	}
}

func TestJumpWritesTheHashAsAString(t *testing.T) {
	got, err := jump(`#loop=a'&item="</script>` + "\n")
	want := `location.hash="#loop=a'\u0026item=\"\u003c/script\u003e\n"`
	if err != nil || got != want {
		t.Fatalf("%s %v", got, err)
	}
}
