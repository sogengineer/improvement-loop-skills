//declscope:namespace run

package runnercli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/clock"
)

func TestMissingFormatBinaryWaitsWithItsReason(t *testing.T) {
	dir := t.TempDir()
	l := loop{dir: dir, path: filepath.Join(dir, "go-runner.jsonl"), clock: clock.NewClock()}
	if err := os.WriteFile(l.path, []byte("{\"format\":99}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var stdout, stderr bytes.Buffer
	if code, done := runPinFormat(ctx, l, "run", &stdout, &stderr); !done || code != exitOK {
		t.Fatalf("待ちの後の終わり方が違う: %d %v %s", code, done, stderr.String())
	}
	raw, err := os.ReadFile(runFormatWaitPath(l))
	var wait runFormatEscalation
	if err != nil || json.Unmarshal(raw, &wait) != nil || wait.Format != 99 || wait.Reason != "format_binary_missing" {
		t.Fatalf("待ちの1枚が違う: %s %v", raw, err)
	}
	stdout.Reset()
	if code, _ := runPinFormat(context.Background(), l, "status", &stdout, &stderr); code != exitOK || !bytes.Contains(stdout.Bytes(), []byte("format_binary_missing")) {
		t.Fatalf("status が待ちの1枚を出さない: %d %s", code, stdout.String())
	}
}

func TestTheEngineLeasesFromTheSettingsLengthenOnlyTheirSteps(t *testing.T) {
	var o options
	base := runLimits(o, GoEngine{})
	g := GoEngine{Leases: map[domain.StepID]time.Duration{domain.StepCheck: 3 * time.Hour, domain.StepPublish: 0}}
	got := runLimits(o, g)
	if got.StepLease(domain.StepCheck) != 3*domain.Span(time.Hour/time.Millisecond) || got.StepTries(domain.StepCheck) != base.StepTries(domain.StepCheck) {
		t.Fatalf("検査のリースが延びない: %d", got.StepLease(domain.StepCheck))
	}
	for _, id := range []domain.StepID{domain.StepPublish, domain.StepImplement, domain.StepReview} {
		if got.StepLease(id) != base.StepLease(id) {
			t.Fatalf("%s のリースが変わった: %d → %d", id, base.StepLease(id), got.StepLease(id))
		}
	}
	o.lease = time.Second
	if runLimits(o, g).StepLease(domain.StepCheck) != 1000 {
		t.Fatal("--lease が設定のリースより弱い")
	}
}

func TestTheLongerDesignLeaseNeverShortensTheOneGivenToTheRunner(t *testing.T) {
	hour := domain.Span(time.Hour / time.Millisecond)
	g := GoEngine{Leases: map[domain.StepID]time.Duration{domain.StepDesign: time.Hour}}
	for given, want := range map[time.Duration]domain.Span{20 * time.Minute: hour, 2 * time.Hour: 2 * hour} {
		var o options
		o.limits.leaseOther = given
		if got := runLimits(o, g).StepLease(domain.StepDesign); got != want {
			t.Fatalf("引数 %s のときの設計のリース %d", given, got)
		}
	}
	if runLimits(options{lease: time.Second}, g).StepLease(domain.StepDesign) != 1000 {
		t.Fatal("--lease が設定のリースより弱い")
	}
}
