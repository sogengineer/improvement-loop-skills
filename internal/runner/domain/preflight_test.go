//declscope:namespace denial

package domain_test

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	record "github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/domain"
)

var denialAt = record.Instant(1797552000000)

var denialTheme = record.NewRun(record.StepDesign, record.NewTarget("t", ""), 1)

func denialStamp(at record.Instant, token int64) record.Stamp {
	return record.NewStamp(at, 1, "a", token)
}

func denialLoop() record.Stamp {
	return record.NewStamp(denialAt, 0, "", 0)
}

const denialText = "Bash(rm -rf build)"

func denialRun(token int64, reason record.Reason, note string) []record.Entry {
	return []record.Entry{
		record.NewIssuedEntry(denialStamp(denialAt, token), denialTheme, denialAt.Add(record.Hour)),
		record.NewReapedEntry(denialStamp(denialAt.Add(record.Minute), token), denialTheme, reason, false).WithNote(note).
			WithUsage(record.NewMissingUsage("返答なく終わった")),
	}
}

func denialApply(t *testing.T, rec record.Record, entries ...record.Entry) record.Record {
	t.Helper()
	for _, e := range entries {
		next, err := rec.Apply(e)
		if err != nil {
			t.Fatalf("%s を受け付けない: %v", e.Kind(), err)
		}
		rec = next
	}
	return rec
}

func TestSameDenialTwiceReachesTheLimit(t *testing.T) {
	limits := domain.TableLimits()
	rec := denialApply(t, record.NewRecord(), denialRun(1, record.PermissionDenied, denialText)...)
	if _, hit := limits.Reached(rec.Lane("a"), record.StepDesign); hit {
		t.Fatal("1回の断りで上限に当たった")
	}
	other := denialApply(t, rec, denialRun(2, record.PermissionDenied, "Bash(git clean -fdx)")...)
	if _, hit := limits.Reached(other.Lane("a"), record.StepDesign); hit {
		t.Fatal("違う断りの2回で上限に当たった")
	}
	rec = denialApply(t, rec, denialRun(2, record.PermissionDenied, denialText)...)
	if reason, hit := limits.Reached(rec.Lane("a"), record.StepDesign); !hit || reason != record.RepeatedDenial {
		t.Fatalf("同じ断りの2回で上限に当たらない: %q %v", reason, hit)
	}
}

func TestDeniedOperationsJoinThePreflightList(t *testing.T) {
	rec := denialApply(t, record.NewRecord(), denialRun(1, record.PermissionDenied, denialText+"\n"+denialText+"\nRead(.env)")...)
	if got := rec.DeniedOperations(); len(got) != 2 || got[0] != denialText {
		t.Fatalf("断られた操作の一覧が違う: %v", got)
	}
	ops := domain.PreflightOperations(rec.DeniedOperations())
	labels := make([]string, 0, len(ops))
	for _, op := range ops {
		labels = append(labels, op.Label().In(message.Japanese))
	}
	joined := strings.Join(labels, "、")
	for _, want := range []string{"worktree への書き込み", "コミット", "作業ブランチへの push", "GitHub の認証", "読むだけのコマンド git status", "前に断られた操作 " + denialText} {
		if !strings.Contains(joined, want) {
			t.Fatalf("空打ちの一覧に %q が無い: %s", want, joined)
		}
	}
	kept := denialApply(t, rec, record.NewEscalatedEntry(denialLoop(), record.RestartBurst, "", 0), record.NewBootedEntry(denialAt, true))
	if len(kept.DeniedOperations()) != 2 {
		t.Fatal("事前点検でないエスカレーションの再開で、断られた操作の一覧が消えた")
	}
	note := domain.PreflightNote([]domain.PreflightFailure{domain.NewPreflightFailure(domain.NewPreflightDenied(denialText), "permissions.deny に当たる")}).In(message.Japanese)
	cleared := denialApply(t, rec, record.NewEscalatedEntry(denialLoop(), record.PreflightDenied, "", 0).WithNote(note))
	if cleared.StallNote() != note || !strings.Contains(note, "トークンは使っていません") {
		t.Fatalf("1枚の文が記録に残らない: %q", cleared.StallNote())
	}
	cleared = denialApply(t, cleared, record.NewBootedEntry(denialAt, true))
	if len(cleared.DeniedOperations()) != 0 || cleared.StallNote() != "" {
		t.Fatalf("事前点検の1枚を見た再開で一覧と文が残る: %v %q", cleared.DeniedOperations(), cleared.StallNote())
	}
}

func TestDenyRuleMatchesTheClaudeCodeForm(t *testing.T) {
	bash := func(cmd string) domain.PreflightOperation { return domain.NewPreflightDenied("Bash(" + cmd + ")") }
	cases := []struct {
		rule string
		op   domain.PreflightOperation
		want bool
	}{
		{"Bash(git push --force *)", bash("git push --force origin x"), true},
		{"Bash(git push * --force)", bash("git push origin --force"), true},
		{"Bash(git push * main)", bash("git push origin feature/x"), false},
		{"Bash(rm:*)", bash("rm -rf build"), true},
		{"Bash(git push --force *)", bash("git status"), false},
		{"Read(.env)", domain.NewPreflightDenied("Read(.env)"), true},
		{"Read(.env)", bash(".env"), false},
		{"Bash", bash("ls"), true},
	}
	for _, c := range cases {
		if got := domain.PreflightDenyMatches(c.rule, c.op); got != c.want {
			t.Errorf("%s を %s(%s) に当てて %v（%v のはず）", c.rule, c.op.Tool(), c.op.Input(), got, c.want)
		}
	}
}

func TestOnlyPermissionDenialsJoinThePreflightList(t *testing.T) {
	for _, reason := range record.Reasons() {
		if reason == record.ReplyRecorded || reason == record.UsageLimit || reason == record.ProviderDown {
			continue
		}
		rec := denialApply(t, record.NewRecord(), denialRun(1, reason, "結果のファイルが無い")...)
		got := rec.DeniedOperations()
		if want := reason == record.PermissionDenied; (len(got) == 1) != want {
			t.Errorf("%s の終わりの文の扱いが違う: %v", reason, got)
		}
	}
}
