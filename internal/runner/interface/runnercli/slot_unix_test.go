//go:build unix

//declscope:namespace run

package runnercli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/clock"
)

const runChecks = 5

func slotRun(id domain.StepID, slice string) domain.Run {
	return domain.NewRun(id, domain.NewTarget("t", slice), 1)
}

func TestRealChecksRunAtMostTheConfiguredNumberAtOnceEvenWhenOneIsKilled(t *testing.T) {
	for _, limit := range []int{1, 2} {
		dir := t.TempDir()
		seen, self := filepath.Join(dir, "seen"), filepath.Join(dir, "loopctl")
		body := "#!/bin/sh\n[ \"$(head -c1 <&3)\" = g ] || exit 3\necho + >> " + seen + "\nsleep 0.2\necho - >> " + seen +
			"\nmkdir " + filepath.Join(dir, "killed") + " 2>/dev/null && kill -9 $$\nexit 0\n"
		if err := os.WriteFile(self, []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
		ports, err := runPorts(loop{dir: dir, clock: clock.NewClock(), engine: GoEngine{Loop: dir, CheckSlots: limit}}, self)
		if err != nil {
			t.Fatal(err)
		}
		var kids []application.Child
		for tries := 0; len(kids) < runChecks; time.Sleep(5 * time.Millisecond) {
			if tries++; tries > 10000 {
				t.Fatalf("上限 %d で、%d 本目の空きが戻らない", limit, len(kids)+1)
			}
			slot, free, err := ports.Slot(slotRun(domain.StepCheck, ""))
			if err != nil {
				t.Fatal(err)
			}
			if !free {
				continue
			}
			stem := filepath.Join(dir, fmt.Sprint(len(kids)))
			kid, err := ports.Processes.StartHeld(application.LaunchSpec{Lane: "t", Token: int64(len(kids) + 1), Order: stem, Result: stem + ".result", Slot: slot})
			if err != nil {
				t.Fatal(err)
			}
			if err := slot.Close(); err != nil {
				t.Fatal(err)
			}
			if err := kid.Release(); err != nil {
				t.Fatal(err)
			}
			kids = append(kids, kid)
		}
		for _, kid := range kids {
			for _, ended := kid.Ended(); !ended; _, ended = kid.Ended() {
				time.Sleep(5 * time.Millisecond)
			}
		}
		raw, err := os.ReadFile(seen)
		if err != nil {
			t.Fatal(err)
		}
		now, most := 0, 0
		for _, mark := range strings.Fields(string(raw)) {
			if mark == "+" {
				now++
			} else {
				now--
			}
			most = max(most, now)
		}
		if most != limit || strings.Count(string(raw), "+") != runChecks {
			t.Fatalf("同時に走った数 %d（上限 %d）: %q", most, limit, raw)
		}
	}
}

func TestOnlyTheStepsThatRunHeavyChecksWaitForASlot(t *testing.T) {
	l := loop{dir: t.TempDir(), engine: GoEngine{CheckSlots: 1}}
	held, free, err := runSlot(l, slotRun(domain.StepCheck, ""))
	if err != nil || !free {
		t.Fatalf("空いているのに取れない: %v", err)
	}
	for _, c := range []struct {
		run      domain.Run
		baseline bool
		free     bool
	}{
		{slotRun(domain.StepCheck, ""), false, false},
		{slotRun(domain.StepPublish, ""), false, false},
		{slotRun(domain.StepIntake, ""), true, false},
		{slotRun(domain.StepImplement, "s1"), true, false},
		{slotRun(domain.StepIntake, ""), false, true},
		{slotRun(domain.StepImplement, "s1"), false, true},
		{slotRun(domain.StepImplement, ""), true, true},
		{slotRun(domain.StepReview, ""), true, true},
	} {
		l.engine.Baseline = c.baseline
		if _, free, err := runSlot(l, c.run); err != nil || free != c.free {
			t.Errorf("%s %q（main の検査 %v）の空き %v（期待 %v）: %v", c.run.Step(), c.run.Target().Slice(), c.baseline, free, c.free, err)
		}
	}
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
	if _, free, err := runSlot(l, slotRun(domain.StepPublish, "")); err != nil || !free {
		t.Fatalf("放した後に取れない: %v", err)
	}
	l.dir = filepath.Join(l.dir, "none")
	if _, free, err := runSlot(l, slotRun(domain.StepCheck, "")); err == nil || free {
		t.Fatal("ロックのファイルを開けないのに、空き待ちとして黙って待つ")
	}
}
