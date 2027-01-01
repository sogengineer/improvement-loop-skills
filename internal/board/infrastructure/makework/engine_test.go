//go:build unix

//declscope:core

package makework

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
)

const engineEnv = "MAKEWORK_FAKE_ENGINE"

// WHY: 下の試験が、声のエンジンの代わりの別プロセスとして起こす
func TestFakeEngineProcess(t *testing.T) {
	address := os.Getenv(engineEnv)
	if address == "" {
		t.Skip("別のプロセスとして起こされたときだけ動く")
	}
	server := &http.Server{Addr: address, ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})}
	t.Fatal(server.ListenAndServe())
}

type engineBench struct {
	studio *Studio
	words  []string
	now    *atomic.Int64
	waits  chan struct{}
	steps  chan struct{}
}

func newEngineBench(t *testing.T) engineBench {
	t.Helper()
	_, _ = newTestStore(t) // WHY: 状態の場所を試験のフォルダにする
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := ln.Addr().String()
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	config := t.TempDir()
	for name, value := range map[string]string{"XDG_CONFIG_HOME": config, "XDG_CACHE_HOME": t.TempDir(), "TTS_URL": "http://" + address, engineEnv: address} {
		t.Setenv(name, value)
	}
	b := engineBench{words: []string{os.Args[0], "-test.run=^TestFakeEngineProcess$"}, now: &atomic.Int64{}, waits: make(chan struct{}), steps: make(chan struct{})}
	raw, err := json.Marshal(map[string]any{"voiceEngine": b.words})
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(config, "improvement-loop", "board.json"), string(raw))
	if b.studio, err = NewStudio("unused"); err != nil {
		t.Fatal(err)
	}
	b.now.Store(int64(time.Hour / time.Millisecond))
	b.studio.now = func() domain.Instant { return domain.Instant(b.now.Load()) }
	b.studio.wait = func(ctx context.Context, _ domain.Span) error {
		select {
		case b.waits <- struct{}{}:
		case <-ctx.Done():
			return ctx.Err()
		}
		select {
		case <-b.steps:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return b
}

func (b engineBench) pass(span time.Duration) {
	b.now.Add(int64(span / time.Millisecond))
	b.steps <- struct{}{}
}

func (b engineBench) up() bool { return b.studio.engineUp(context.Background()) }

func (b engineBench) start(t *testing.T, dir string) *exec.Cmd {
	t.Helper()
	if err := os.MkdirAll(dir, ownerOnly); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(b.words[0], b.words[1:]...)
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill() // WHY: もう居なければ何もしない
	})
	eventually(t, "エンジン", b.up)
	return cmd
}

func TestTheGuardedEngineStaysWhileWorkingAndStopsAfterUse(t *testing.T) {
	b := newEngineBench(t)
	var guard errgroup.Group
	guard.Go(func() error { return b.studio.Guard(context.Background()) })
	<-b.waits
	eventually(t, "エンジン", b.up)
	lock, err := oslock.TryLock(filepath.Join(b.studio.root, workLock))
	if err != nil {
		t.Fatal(err)
	}
	b.pass(time.Hour)
	<-b.waits
	if !b.up() {
		t.Fatal("作っている間に止めた")
	}
	if err := errors.Join(b.studio.askedEngine(), lock.Close()); err != nil {
		t.Fatal(err)
	}
	b.pass(time.Minute)
	<-b.waits
	if !b.up() {
		t.Fatal("声の頼みの直後に止めた")
	}
	b.pass(time.Hour)
	if err := guard.Wait(); err != nil {
		t.Fatal(err)
	}
	eventually(t, "止まる", func() bool { return !b.up() })
}

func TestAnEngineStartedByAPersonIsLeftRunning(t *testing.T) {
	b := newEngineBench(t)
	b.start(t, t.TempDir())
	if err := errors.Join(b.studio.Guard(context.Background()), b.studio.SweepEngine()); err != nil {
		t.Fatal(err)
	}
	if !b.up() {
		t.Fatal("人が起こしたエンジンを止めた")
	}
}

func TestAnEngineLeftByACrashedGuardIsStopped(t *testing.T) {
	b := newEngineBench(t)
	orphan := b.start(t, filepath.Join(b.studio.root, engineDir))
	if err := b.studio.SweepEngine(); err != nil {
		t.Fatal(err)
	}
	if err := orphan.Wait(); err == nil {
		t.Fatal("止められていない")
	}
}

func TestTheNextVoiceUseStopsAnEngineLeftByACrashedGuardButNotWhileWorking(t *testing.T) {
	b := newEngineBench(t)
	orphan := b.start(t, filepath.Join(b.studio.root, engineDir))
	restart := errors.New("番を起こし直した")
	b.studio.spawn = func([]string, string, string, *os.File) error { return restart }
	lock, err := oslock.TryLock(filepath.Join(b.studio.root, workLock))
	if err != nil {
		t.Fatal(err)
	}
	if err := b.studio.engine(context.Background()); err != nil || !b.up() {
		t.Fatal("作っている間に止めた", err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	if err := b.studio.engine(context.Background()); !errors.Is(err, restart) {
		t.Fatal(err)
	}
	if err := orphan.Wait(); err == nil {
		t.Fatal("止められていない")
	}
}

func TestWithoutAWayToStartItNothingIsSpawned(t *testing.T) {
	b := newEngineBench(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	b.studio.spawn = func([]string, string, string, *os.File) error {
		t.Fatal("起こし方が無いのに起こした")
		return nil
	}
	if err := b.studio.engine(context.Background()); !errors.Is(err, errNoEngine) {
		t.Fatal(err)
	}
}
