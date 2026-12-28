//go:build unix

//declscope:namespace resume

package runnercli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/launch"
)

type resumeCase struct {
	t      *testing.T
	l      loop
	lock   *os.File
	starts int
	slept  time.Duration
}

func newResumeCase(t *testing.T, held bool, entries ...domain.Entry) *resumeCase {
	t.Helper()
	l, err := openLoop(t.TempDir(), clock.NewClock())
	if err != nil {
		t.Fatal(err)
	}
	c := &resumeCase{t: t, l: l}
	for _, e := range append([]domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "digest", 1)}, entries...) {
		if _, err := l.record.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	if held {
		c.take()
	}
	t.Cleanup(c.drop)
	return c
}

func (c *resumeCase) take() {
	lock, err := oslock.TryLock(oslock.RunnerLock(filepath.Dir(c.l.dir)))
	if err != nil {
		c.t.Fatal(err)
	}
	c.lock = lock
}

func (c *resumeCase) drop() {
	if c.lock != nil {
		_ = c.lock.Close() // WHY: 2回目の閉じる誤りは試験に響かない
		c.lock = nil
	}
}

// WHY: 起こす時にロックを取れなければ、動いているランナーがあるのに2つ目を起こしている
func (c *resumeCase) resume(onSleep func(), start func() error) int {
	var stderr bytes.Buffer
	sleep := func(d time.Duration) error {
		c.slept += d
		onSleep()
		return nil
	}
	return resume(c.l, sleep, func() error {
		c.starts++
		if err := start(); err != nil {
			return err
		}
		c.take()
		return nil
	}, &stderr)
}

func (c *resumeCase) resumed() int {
	entries, err := c.l.record.Entries()
	if err != nil {
		c.t.Fatal(err)
	}
	n := 0
	for _, e := range entries {
		if e.Kind() == domain.Booted && e.Resume() {
			n++
		}
	}
	return n
}

func resumeHalt() domain.Entry {
	return domain.NewInstructionEntry(domain.NewStamp(2, 0, "", 0), domain.Halt)
}

func resumeStall(note string) domain.Entry {
	return domain.NewEscalatedEntry(domain.NewStamp(2, 0, "", 0), domain.RunTimeLimit, "", 0).WithNote(note)
}

func TestResumeStartsOnlyWhenNoRunnerIsAlive(t *testing.T) {
	nothing, started := func() {}, func() error { return nil }
	for _, c := range []struct {
		name            string
		held            bool
		entries         []domain.Entry
		code            int
		resumed, starts int
	}{
		{"動いている", true, nil, exitOK, 0, 0},
		{"落ちた", false, nil, exitOK, 1, 1},
		{"止めた", false, []domain.Entry{resumeHalt()}, exitOK, 1, 1},
		{"止めているがまだ居る", true, []domain.Entry{resumeHalt()}, exitOK, 1, 0},
		{"ループ全体の停止で待っている", true, []domain.Entry{resumeStall("")}, exitOK, 1, 0},
		{"ループ全体の停止の後に落ちた", false, []domain.Entry{resumeStall("")}, exitOK, 1, 1},
		{"終わったループ", false, []domain.Entry{resumeStall(engine.FollowEndNote)}, exitError, 0, 0},
	} {
		rc := newResumeCase(t, c.held, c.entries...)
		if code := rc.resume(nothing, started); code != c.code || rc.resumed() != c.resumed || rc.starts != c.starts {
			t.Errorf("%s: 終了コード %d・再開の行 %d・起こした回数 %d（%d・%d・%d のはず）", c.name, code, rc.resumed(), rc.starts, c.code, c.resumed, c.starts)
		}
	}
}

func TestResumeStartsAfterTheHaltingRunnerLeaves(t *testing.T) {
	rc := newResumeCase(t, true, resumeHalt())
	if code := rc.resume(rc.drop, func() error { return nil }); code != exitOK || rc.starts != 1 || rc.slept != resumeSettle {
		t.Fatalf("終わりかけのランナーの後に起こさない: %d・%d 回・%s", code, rc.starts, rc.slept)
	}
}

func TestResumeTellsWhenTheRunnerDoesNotStart(t *testing.T) {
	rc := newResumeCase(t, false)
	if code := rc.resume(func() {}, func() error { return errors.New("起こせない") }); code != ExitResumeNotStarted {
		t.Fatalf("起こせないときの終了コード %d", code)
	}
	rc = newResumeCase(t, false)
	var stderr bytes.Buffer
	sleep := func(d time.Duration) error { rc.slept += d; return nil }
	if code := resume(rc.l, sleep, func() error { return nil }, &stderr); code != ExitResumeNotStarted || rc.slept != resumeLimit || stderr.Len() == 0 {
		t.Fatalf("ロックを取らないときの終了コード %d・待ち %s・%q", code, rc.slept, stderr.String())
	}
}

func TestResumeUsesTheKeptLimitsOnlyWhenEveryArgumentIsALimit(t *testing.T) {
	given, err := parse([]string{"--config", "/c.yaml", "--theme-tries", "7", "--lease-drive", "50m"})
	if err != nil {
		t.Fatal(err)
	}
	rc, config := newResumeCase(t, false), filepath.Join(t.TempDir(), "c.yaml")
	loopDir, plain := filepath.Dir(rc.l.dir), []string{"runner", "--config", config}
	kept, calls := resumeEnv(t, 1)
	started := func() []string {
		t.Helper()
		var got []string
		if err := resumeStart(options{config: config}, rc.l, func(_ string, args []string, _ string) error { got = args; return nil }); err != nil {
			t.Fatal(err)
		}
		return got
	}
	if err := os.WriteFile(filepath.Join(rc.l.dir, "launch.json"), []byte(`["--theme-tries","9"]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := started(); !slices.Equal(got, plain) {
		t.Fatalf("ループのフォルダの控えを使った: %v", got)
	}
	if err := launch.Keep(loopDir, given.limits.args()); err != nil {
		t.Fatal(err)
	}
	if got := started(); !slices.Equal(got, append(slices.Clone(plain), given.limits.args()...)) || !slices.Contains(got, "50m0s") {
		t.Fatalf("前と同じ上限で起こさない: %v", got)
	}
	for _, body := range []string{"", "{", `{"exe":"/tmp/x"}`, `[1]`, `null`, `["--theme-tries","7","--config","/evil.yaml"]`, `["--theme-tries","7","--resume"]`,
		`["--theme-tries","7","--bin","/tmp/x"]`, `["--lease","1s"]`, `["--unknown","1"]`, `["--theme-tries","x"]`, `["--theme-tries","7","service"]`, `["instruct"]`} {
		if err := os.WriteFile(kept(), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := started(); !slices.Equal(got, plain) {
			t.Errorf("控え %q から引数を作った: %v", body, got)
		}
	}
	if got := calls(); strings.Contains(got, "kickstart") {
		t.Fatalf("登録の無いランナーを OS に起こさせた: %s", got)
	}
}

func TestARunKeepsItsLimitsForTheResume(t *testing.T) {
	resumeEnv(t, 1)
	rc := newResumeCase(t, false, resumeHalt())
	given, err := parse([]string{"--config", "/c.yaml", "--theme-tries", "7"})
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	if code := run(context.Background(), given, rc.l, &stderr); code != exitOK {
		t.Fatalf("止めたループのランナーの終了コード %d: %s", code, stderr.String())
	}
	var got []string
	detach := func(_ string, args []string, _ string) error { got = args; return nil }
	if err := resumeStart(given, rc.l, detach); err != nil || !slices.Equal(got, append([]string{"runner", "--config", "/c.yaml"}, given.limits.args()...)) {
		t.Fatalf("起こしたときの上限で再開しない: %v %v", got, err)
	}
}

func TestResumeLetsTheOSStartARegisteredRunner(t *testing.T) {
	rc := newResumeCase(t, false)
	_, calls := resumeEnv(t, 0)
	err := resumeStart(options{config: "/c.yaml"}, rc.l, func(string, []string, string) error { return errors.New("切り離して起こした") })
	if err != nil || !strings.Contains(calls(), "kickstart gui/") {
		t.Fatalf("OS に登録したランナーを OS に起こさせない: %v %s", err, calls())
	}
}

// WHY: 本物の launchctl と利用者の控えの場所を使うと、この Mac のジョブと控えに触れる
func resumeEnv(t *testing.T, exit int) (kept, calls func() string) {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	script := fmt.Sprintf("#!/bin/sh\necho \"$@\" >> '%s'\nexit %d\n", log, exit)
	if err := os.WriteFile(filepath.Join(dir, "launchctl"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("XDG_CACHE_HOME", dir)
	kept = func() string {
		t.Helper()
		found, err := filepath.Glob(filepath.Join(dir, "improvement-loop", "launch", "*.json"))
		if err != nil || len(found) != 1 {
			t.Fatalf("控えが1つでない: %v %v", found, err)
		}
		return found[0]
	}
	return kept, func() string {
		t.Helper()
		raw, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
}
