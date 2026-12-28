//declscope:core

package desktop

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"golang.org/x/sync/errgroup"
)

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
	for _, path := range []string{"/board.json", "/theme.json?loop=k", "/pulls.json", "/pull.json"} {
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
