//declscope:core

package pulls

import "testing"

func TestJudgeStopsOnEveryRow(t *testing.T) {
	ready := NewFacts(true, false).Seeing(StateOpen, true, false, ConflictNone, ChecksPassed).Direct(true)
	rows := []struct {
		name  string
		facts Facts
		want  Result
	}{
		{"何も渡していない", Facts{}, ResultRefused},
		{"マージ待ちでない", NewFacts(false, false).Seeing(StateOpen, true, false, ConflictNone, ChecksPassed), ResultRefused},
		{"PR を見ていない", NewFacts(true, false), ResultClosed},
		{"マージ済み", ready.Seeing(StateMerged, true, false, ConflictNone, ChecksPassed), ResultClosed},
		{"知らない状態", ready.Seeing("queued", true, false, ConflictNone, ChecksPassed), ResultClosed},
		{"先頭が違う", ready.Seeing(StateOpen, false, false, ConflictNone, ChecksPassed), ResultMoved},
		{"マージキューを使う先", ready.Direct(false), ResultQueue},
		{"直に入るかを聞いていない", NewFacts(true, false).Seeing(StateOpen, true, false, ConflictNone, ChecksPassed), ResultQueue},
		{"draft", ready.Seeing(StateOpen, true, true, ConflictNone, ChecksPassed), ResultDraft},
		{"取り込み中", NewFacts(true, true).Seeing(StateOpen, true, false, ConflictNone, ChecksPassed).Direct(true), ResultBusy},
		{"コンフリクト", ready.Seeing(StateOpen, true, false, ConflictFound, ChecksPassed), ResultConflict},
		{"計算中", ready.Seeing(StateOpen, true, false, ConflictUnknown, ChecksPassed), ResultUnknown},
		{"知らないコンフリクトの語", ready.Seeing(StateOpen, true, false, "maybe", ChecksPassed), ResultUnknown},
		{"検査が落ちた", ready.Seeing(StateOpen, true, false, ConflictNone, ChecksFailed), ResultChecks},
		{"検査の途中", ready.Seeing(StateOpen, true, false, ConflictNone, ChecksRunning), ResultChecks},
		{"検査を確かめられていない", ready.Seeing(StateOpen, true, false, ConflictNone, ChecksUnknown), ResultChecks},
		{"知らない検査の語", ready.Seeing(StateOpen, true, false, ConflictNone, "queued"), ResultChecks},
		{"Approve が無い", ready.WithApproval(true, false), ResultUnapproved},
		{"検査が無い", ready.Seeing(StateOpen, true, false, ConflictNone, ChecksNone), Pass},
		{"Approve がある", ready.WithApproval(true, true), Pass},
		{"Approve が要らない", ready.WithApproval(false, false), Pass},
	}
	for _, row := range rows {
		if got := Judge(row.facts); got != row.want {
			t.Errorf("%s: %q を返した（%q のはず）", row.name, got, row.want)
		}
	}
}

func TestAwaitsConflictOnlyWhenNothingElseStops(t *testing.T) {
	pending := NewFacts(true, false).Seeing(StateOpen, true, false, ConflictUnknown, ChecksPassed).Direct(true)
	if !pending.AwaitsConflict() || Judge(pending) != ResultUnknown {
		t.Fatal("計算中だけが理由なら待つ。待つかを聞いても判定は変わらない")
	}
	for name, facts := range map[string]Facts{
		"検査が落ちた":      pending.Seeing(StateOpen, true, false, ConflictUnknown, ChecksFailed),
		"Approve が無い": pending.WithApproval(true, false),
		"マージキュー":      pending.Direct(false),
		"draft":       pending.Seeing(StateOpen, true, true, ConflictUnknown, ChecksPassed),
		"知らない語":       pending.Seeing(StateOpen, true, false, "maybe", ChecksPassed),
		"計算が済んでいる":    pending.Seeing(StateOpen, true, false, ConflictNone, ChecksPassed),
	} {
		if facts.AwaitsConflict() {
			t.Errorf("%s: 待たない", name)
		}
	}
}
