//go:build unix

//declscope:core

package makework

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/videomake"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const fakeVoiceTool = `#!/bin/sh
case "$2" in
list) echo '{"ok":true,"engine":"E 1","voices":[{"speaker":"3","name":"声A","license":"L"}]}' ;;
sample)
  if [ -e "$FAKE_BROKEN" ]; then echo '{"ok":false,"error":{"message":"読めない声"}}'; exit 2; fi
  while [ "$1" != --out ]; do shift; done
  printf wav > "$2"
  echo '{"ok":true}' ;;
esac
`

func TestASampleMadeOnceIsKeptAndAFailureKeepsItsReason(t *testing.T) {
	_, _ = newTestStore(t) // WHY: 状態の場所を試験のフォルダにする
	dir := t.TempDir()
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	broken := filepath.Join(dir, "broken")
	for name, value := range map[string]string{"XDG_CONFIG_HOME": dir, "XDG_CACHE_HOME": filepath.Join(dir, "cache"),
		"TTS_URL": server.URL, "PATH": dir + ":/bin:/usr/bin", "FAKE_BROKEN": broken} {
		t.Setenv(name, value)
	}
	executable(t, filepath.Join(dir, "node"), fakeVoiceTool)
	studio, err := NewStudio("unused")
	if err != nil {
		t.Fatal(err)
	}
	var spawned []string
	studio.plugin = func() (string, error) { return dir, nil }
	studio.spawn = func(args []string, _, _ string, _ *os.File) error {
		spawned = append(spawned, strings.Join(args, " "))
		return nil
	}
	sample := func(speed float64) Sample {
		t.Helper()
		got, err := studio.Sample("3", speed)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := sample(1.1); got != (Sample{}) || len(spawned) != 1 || spawned[0] != "video sample 3 1.1" {
		t.Fatal(got, spawned)
	}
	if err := studio.MakeSample(context.Background(), "3", 1.1); err != nil {
		t.Fatal(err)
	}
	made := sample(1.1)
	if made.Path == "" {
		t.Fatal(made)
	}

	write(t, broken, "")
	if err := studio.MakeSample(context.Background(), "3", 0.9); err == nil {
		t.Fatal("作れないはず")
	}
	if got := sample(0.9); !strings.Contains(got.Failed, "読めない声") {
		t.Fatal(got)
	}
	later := studio.now().Add(domain.Span(time.Hour / time.Millisecond))
	studio.now = func() domain.Instant { return later }
	if got := sample(0.9); got.Failed != "" || len(spawned) != 2 {
		t.Fatal("時間が経っても作り直さない", got, spawned)
	}
	if err := studio.MakeSample(context.Background(), "99", 1); err == nil {
		t.Fatal("一覧に無い声を作った")
	}

	server.Close()
	ask(t, studio)
	if got := sample(1.1); got.Path != made.Path || read(t, got.Path) != "wav" {
		t.Fatal("止めた後と消した後に聞けない", got)
	}
	if list, err := studio.Voices(context.Background()); err != nil || len(list.Voices) != 1 || list.Engine != "E 1" {
		t.Fatal(list, err)
	}
}

// WHY: 動画を1つ作りかけて消しても、声の控えは別の場所なので残る
func ask(t *testing.T, studio *Studio) {
	t.Helper()
	if _, err := studio.Flow.Ask(videomake.NewTarget("loop", "o/r", 1), testOrder(t, openOrder)); err != nil {
		t.Fatal(err)
	}
	state, err := studio.Flow.Store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := studio.Flow.Drop(state.Current()); err != nil {
		t.Fatal(err)
	}
}
