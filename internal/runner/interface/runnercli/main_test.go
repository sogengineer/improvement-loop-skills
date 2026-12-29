//declscope:core

package runnercli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestServiceArgsKeepTheLimits(t *testing.T) {
	given, err := parse([]string{"--config", "/c.yaml", "--engine", "/e.py", "--python", "python3", "--theme-run-time", "8h", "--theme-tokens", "150000000",
		"--restart-window", "1h", "--restart-limit", "5", "--escalation-window", "30m", "--escalation-limit", "3",
		"--theme-tries", "80", "--lease-implement", "2h", "--lease-fix", "45m", "--lease-drive", "50m", "--lease-other", "25m", "--record-wait", "90m"})
	if err != nil {
		t.Fatal(err)
	}
	again, err := parse(append([]string{"--config", "/c.yaml"}, given.limits.args()...))
	if err != nil || !reflect.DeepEqual(again.limits, given.limits) {
		t.Fatalf("読み直した上限が違う: %+v %+v %v", again.limits, given.limits, err)
	}
	plain, err := parse([]string{"--config", "/c.yaml"})
	if err != nil || plain.limits.rescheduleTime != 6*time.Hour || plain.limits.themeRunTime != 10*time.Hour || plain.limits.themeTokens != 150_000_000 || plain.limits.restartLimit != 3 ||
		plain.limits.restartWindow != time.Hour || plain.limits.escalationLimit != 3 || plain.limits.escalationWindow != time.Hour ||
		plain.limits.themeTries != 100 || plain.limits.leaseImplement != 90*time.Minute ||
		plain.limits.leaseDrive != time.Hour || plain.limits.leaseOther != 20*time.Minute {
		t.Fatalf("既定の上限が違う: %+v %v", plain.limits, err)
	}
	set := given.limits.limits()
	if set.ThemeTries() != 80 || set.StepLease(domain.StepImplement) != 2*domain.Hour || set.StepTries(domain.StepImplement) != 5 ||
		set.StepLease(domain.StepAccept) != 50*domain.Minute || set.StepLease(domain.StepDesign) != 25*domain.Minute || set.StepLease(domain.StepReview) != 25*domain.Minute ||
		set.StepLease(domain.StepCheck) != domain.Hour {
		t.Fatalf("設定した上限がランナーの上限に入らない: %d", set.ThemeTries())
	}
	if serviceAction(options{rest: []string{"install"}}) != nil || serviceAction(options{rest: []string{"start"}}) == nil {
		t.Fatal("service の動きの見分けが違う")
	}
}

func TestUsageTellsTheCurrentLimits(t *testing.T) {
	text := usage().In(message.Japanese)
	for _, want := range []string{"--restart-window 1h0m0s", "--restart-limit 3", "--escalation-limit 3", "--theme-tries 100", "--lease-implement 1h30m0s",
		"--lease-drive 1h0m0s", "--lease-other 20m0s", "--reschedule-time 6h0m0s"} {
		if !strings.Contains(text, want) {
			t.Errorf("使い方の文に %q が無い: %s", want, text)
		}
	}
}

func TestAWordTheRunnerDoesNotKnowIsRefusedBeforeAnythingOpens(t *testing.T) {
	opened := false
	choose := func(string) (GoEngine, bool, error) { opened = true; return GoEngine{}, false, nil }
	for _, sub := range [][]string{nil, {"status"}, {"resume"}} {
		var stdout, stderr bytes.Buffer
		code := Main(append(sub, "--config", "/c.yaml", "stauts"), &stdout, &stderr, choose)
		if code != exitUsage || opened || !strings.Contains(stderr.String(), "stauts") {
			t.Fatalf("%v: 余った語があるのに進んだ %d %v %s", sub, code, opened, stderr.String())
		}
	}
	if _, runs, foreground := Runs([]string{"--config", "/c.yaml", "stauts"}); runs || foreground {
		t.Fatal("打ち間違いを、回す呼び方と読んだ")
	}
}

func TestTheConfigToStartIsTheOneTheRunnerReads(t *testing.T) {
	config, runs, foreground := Runs([]string{"--config", "/a.yaml", "--text", "--config=/b.yaml"})
	if config != "/a.yaml" || !runs || !foreground {
		t.Fatalf("別の設定を始める %q %v %v", config, runs, foreground)
	}
}

func TestRunnerRefusesALoopItCannotOpen(t *testing.T) {
	for _, c := range []struct {
		name string
		err  error
	}{{"開けたと言わない", nil}, {"設定の誤り", errors.New("設定に reports-dir が無い")}} {
		harness := t.TempDir()
		choose := func(string) (GoEngine, bool, error) { return GoEngine{Loop: harness}, false, c.err }
		for _, args := range [][]string{{"--config", "/c.yaml"}, {"status", "--config", "/c.yaml"}, {"instruct", "--config", "/c.yaml", "halt"}} {
			var stdout, stderr bytes.Buffer
			code := Main(args, &stdout, &stderr, choose)
			_, made := os.Stat(filepath.Join(harness, "go-runner"))
			if code != exitError || stderr.Len() == 0 || made == nil {
				t.Errorf("%s %v: 開けないループで誤りにならない: %d %q（置き場を作った %v）", c.name, args, code, stderr.String(), made == nil)
			}
		}
	}
}
