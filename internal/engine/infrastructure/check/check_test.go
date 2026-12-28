//declscope:core

package check

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type tickClock struct{ at domain.Instant }

func (c *tickClock) Now() domain.Instant {
	c.at += 10
	return c.at
}

func script(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "cmd.sh")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

const planSample = `## 検査の選び方

- 差分: base=main・merge-base=abc・3 ファイル
- 段: check（変異は PR の前の段で回す）
- 判定: 差分の組から選んだ

| 検査 | 判定 | 理由 |
|---|---|---|
| GO1 Go の lint | 回す | go の組 |
| M1 性質の変異 | 回さない | check の段では外す（決定 B。PR の前の段で1回回す） |
| G1 配る実行ファイル | 回す | go の組 |
| T1 TLA+ | 回さない | 引き金の組が差分に無い |
`

func TestPlanJoinsTheChosenChecksIntoOneGroup(t *testing.T) {
	c := NewChecks([]string{script(t, "cat <<'EOF'\n"+planSample+"EOF\n")}, nil, nil, (&tickClock{}).Now, Commands{})
	got, reason, err := c.Plan(context.Background(), t.TempDir())
	if err != nil || len(got) != 1 || got[0] != "GO1,G1" || reason != "" {
		t.Fatalf("%v %q %v", got, reason, err)
	}
}

// WHY: 「すべて回す」の理由を返さないと記録に届かず、重い検査の割合がいつも0になる
func TestPlanReturnsTheFullRunReason(t *testing.T) {
	all := strings.Replace(planSample, "- 判定: 差分の組から選んだ", "- 判定: すべて回す（すべて回す組（DEP）の定義が変わった）", 1)
	c := NewChecks([]string{script(t, "cat <<'EOF'\n"+all+"EOF\n")}, nil, nil, (&tickClock{}).Now, Commands{})
	got, reason, err := c.Plan(context.Background(), t.TempDir())
	if err != nil || len(got) != 1 || reason != "すべて回す組（DEP）の定義が変わった" {
		t.Fatalf("%v %q %v", got, reason, err)
	}
}

func TestPlanHasNoGroupWhenNothingIsChosen(t *testing.T) {
	none := strings.ReplaceAll(planSample, "| 回す |", "| 回さない |")
	c := NewChecks([]string{script(t, "cat <<'EOF'\n"+none+"EOF\n")}, nil, nil, (&tickClock{}).Now, Commands{})
	got, _, err := c.Plan(context.Background(), t.TempDir())
	if err != nil || len(got) != 0 {
		t.Fatalf("%v %v", got, err)
	}
}

func TestPlanErrorsWhenTheToolFails(t *testing.T) {
	c := NewChecks([]string{script(t, "echo 表を読めない >&2; exit 1")}, nil, nil, (&tickClock{}).Now, Commands{})
	if _, _, err := c.Plan(context.Background(), t.TempDir()); err == nil {
		t.Fatal("選び方が落ちたのに組を返した")
	}
}

func TestRunReportsPassFailAndTime(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "good")
	run := script(t, `[ -f "`+marker+`" ] || { printf '=== GO1 ===\n\n失敗: GO1（終了コード 3）\n'; exit 3; }`)
	c := NewChecks(nil, []string{run}, nil, (&tickClock{}).Now, Commands{})
	ok, _, err := c.Run(context.Background(), t.TempDir(), "GO1")
	if ok || err == nil {
		t.Fatalf("落ちる組 %v %v", ok, err)
	}
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	ok, took, err := c.Run(context.Background(), t.TempDir(), "GO1")
	if !ok || err != nil || took != 10 {
		t.Fatalf("通る組 %v %v %v", ok, took, err)
	}
}

func TestTheFailedCheckIsNamedFromTheRunOutput(t *testing.T) {
	if got := failedLine("=== GO1 ===\n\n失敗: GO1（終了コード 3）\n", "x"); !strings.HasPrefix(got, "GO1（終了コード 3）\n") || !strings.HasSuffix(got, "\nx") {
		t.Fatalf("%q", got)
	}
	if got := failedLine("", "a\nb\n"); got != "a\nb" {
		t.Fatalf("%q", got)
	}
}

func TestRunErrorsWhenTheCommandCannotStart(t *testing.T) {
	c := NewChecks(nil, []string{"/no/such/command"}, nil, (&tickClock{}).Now, Commands{})
	if _, _, err := c.Run(context.Background(), t.TempDir(), "x"); err == nil {
		t.Fatal("起こせないのに成功した")
	}
}
