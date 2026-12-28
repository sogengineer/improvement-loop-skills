package recordfile

import (
	"bytes"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func lineDrawEntry(t *rapid.T) domain.Entry {
	at := domain.Instant(rapid.Int64Range(1, 4_000_000_000_000).Draw(t, "at"))
	stamp := domain.NewStamp(at, rapid.IntRange(0, 9).Draw(t, "round"), rapid.SampledFrom([]string{"", "r1", "r1/a", "r2/a/s1"}).Draw(t, "lane"),
		rapid.Int64Range(0, 99).Draw(t, "token"))
	run := domain.NewRun(rapid.SampledFrom(domain.StepIDs()).Draw(t, "step"),
		domain.NewTarget(rapid.SampledFrom([]string{"", "a"}).Draw(t, "theme"), rapid.SampledFrom([]string{"", "s1"}).Draw(t, "slice")),
		rapid.IntRange(1, 5).Draw(t, "attempt"))
	usage := domain.NewMissingUsage("エージェントを起こしていない")
	model := ""
	if rapid.Bool().Draw(t, "usage") {
		usage, model = domain.NewUsage(rapid.Int64Range(0, 9).Draw(t, "in"), rapid.Int64Range(0, 9).Draw(t, "out"), rapid.Int64Range(0, 9).Draw(t, "cache")), "sonnet"
	}
	note := rapid.SampledFrom([]string{"", "git push\ngh pr edit"}).Draw(t, "note")
	switch rapid.SampledFrom(domain.EntryKinds()).Draw(t, "kind") {
	case domain.LoopStarted:
		return domain.NewLoopStartedEntry(at, "2.0.0", "sha256:0f", rapid.IntRange(1, 9).Draw(t, "rounds"))
	case domain.Booted:
		return domain.NewBootedEntry(at, rapid.Bool().Draw(t, "resume"))
	case domain.Issued:
		return domain.NewIssuedEntry(stamp, run, at+1).WithSeat("sonnet", "main").WithPlace("/w", []string{"/w"})
	case domain.Spawned:
		return domain.NewSpawnedEntry(stamp, domain.NewGroup(rapid.IntRange(1, 99999).Draw(t, "pgid"), "Mon Jan  4 00:02:00 2027"))
	case domain.RunEnded:
		return lineDrawRunEnded(t, at, stamp, run).WithSeat(model, "main").WithUsage(usage).WithNote(note)
	case domain.CheckRan:
		return domain.NewCheckRanEntry(stamp, "G1", "4b825dc6", rapid.Bool().Draw(t, "passed"), domain.Span(rapid.Int64Range(0, 9999).Draw(t, "took")),
			rapid.SampledFrom([]string{"", "検査の表を変えた"}).Draw(t, "full"))
	case domain.Answered:
		return domain.NewAnsweredEntry(stamp, `{"question":"q1","choice":"keep"}`)
	case domain.EscalatedKind:
		return domain.NewEscalatedEntry(stamp, rapid.SampledFrom(domain.EscalationCauses()).Draw(t, "cause"),
			rapid.SampledFrom(append(domain.Reasons(), "")).Draw(t, "reason"), rapid.IntRange(0, 3).Draw(t, "count")).WithNote(note)
	case domain.InstructionKind:
		return domain.NewInstructionEntry(stamp, rapid.SampledFrom(domain.Instructions()).Draw(t, "instruction")).WithNote(note)
	case domain.Steered:
		return domain.NewSteeredEntry(stamp, note)
	}
	return domain.NewWokeEntry(stamp)
}

func lineDrawRunEnded(t *rapid.T, at domain.Instant, stamp domain.Stamp, run domain.Run) domain.Entry {
	switch rapid.IntRange(0, 2).Draw(t, "end") {
	case 0:
		e, err := domain.NewJudgedEntry(stamp, run, rapid.SampledFrom(domain.GateDecisions()).Draw(t, "decision"), rapid.Bool().Draw(t, "closes"),
			rapid.SampledFrom([]string{"", `{"check":{"tree":"4b","passed":true}}`}).Draw(t, "result"))
		if err != nil {
			t.Fatal(err)
		}
		return e.WithMovedTree(rapid.SampledFrom([]string{"", "7c1e"}).Draw(t, "moved"))
	case 1:
		return domain.NewDeferredEntry(stamp, run, domain.UsageLimit, at+1)
	}
	return domain.NewReapedEntry(stamp, run, rapid.SampledFrom(domain.Reasons()).Draw(t, "reason"), rapid.Bool().Draw(t, "occupied"))
}

func TestLineReadsBackTheSameEntry(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		first, err := EncodeLine(lineDrawEntry(t))
		if err != nil {
			t.Fatal(err)
		}
		if bytes.ContainsRune(first, '\n') {
			t.Fatalf("1行に改行がある: %s", first)
		}
		back, err := DecodeLine(first)
		if err != nil {
			t.Fatalf("書いた行を読めない: %v\n%s", err, first)
		}
		again, err := EncodeLine(*back)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(first, again) {
			t.Fatalf("読み直すと違う行になった\n%s\n%s", first, again)
		}
	})
}

func TestLineRefusesWhatItCannotFold(t *testing.T) {
	const head = `{"format":2,"kind":"run_ended","at":"2027-01-04T00:00:00Z","round":1,"lane":"r1/a","token":1,"step":"check","attempt":1,`
	cases := map[string]string{
		"形の版1の行": `{"format":1,"kind":"booted","at":"2027-01-04T00:00:00Z"}`,
		"レーンを閉じる行（版1の種類）":    `{"format":2,"kind":"closed","at":"2027-01-04T00:00:00Z","lane":"r1/a"}`,
		"読めない行を寄せた行（版1の種類）":  `{"format":2,"kind":"unreadable","at":"2027-01-04T00:00:00Z","count":1}`,
		"トークンも取れない訳も無い終わり":   head + `"outcome":"reaped","reason":"no_reply"}`,
		"モデルの無いトークン":         head + `"outcome":"reaped","reason":"no_reply","usage":{"input":1,"output":1,"cache":0}}`,
		"通過判定の値と終わり方の食い違い":   head + `"outcome":"progressed","reason":"reply_recorded","decision":"redo","usage_missing":"x"}`,
		"通過判定の値の無い、進んだ終わり":   head + `"outcome":"progressed","reason":"reply_recorded","usage_missing":"x"}`,
		"知らない通過判定の値":         head + `"outcome":"progressed","reason":"reply_recorded","decision":"skip","usage_missing":"x"}`,
		"JSON でない行":          `{"format":2,`,
		"古いステップの id の実行の始まり": `{"format":2,"kind":"issued","at":"2027-01-04T00:00:00Z","round":1,"lane":"r1/a","token":1,"step":"4.impl","attempt":1}`,
		"古いキー（stage）だけを持つ行":  strings.Replace(head, `"step"`, `"stage"`, 1) + `"outcome":"asked","reason":"reply_recorded","decision":"ask","usage_missing":"x"}`,
	}
	for name, raw := range cases {
		if _, err := DecodeLine([]byte(raw)); err == nil {
			t.Errorf("%s を読めてしまった: %s", name, raw)
		}
	}
}

func TestLineKeepsTheSteeringTextAndTellsAnOldBootApart(t *testing.T) {
	const text = "1行目\n2行目"
	raw, err := EncodeLine(domain.NewSteeredEntry(domain.NewStamp(5, 1, "r1/a", 0), text))
	if err != nil {
		t.Fatal(err)
	}
	back, err := DecodeLine(raw)
	if err != nil || back.Kind() != domain.Steered || back.Note() != text || back.Lane() != "r1/a" || back.Round() != 1 {
		t.Fatalf("指定の行が読み直すと変わった: %s %v", raw, err)
	}
	old, err := DecodeLine([]byte(`{"format":2,"kind":"booted","at":"2027-01-04T00:00:00Z"}`))
	if err != nil || old.EngineVersion() != "" {
		t.Fatalf("前の版の起動の行に、今の版が付いた: %+v %v", old, err)
	}
	if raw, err = EncodeLine(domain.NewBootedEntry(5, false)); err != nil {
		t.Fatal(err)
	}
	if now, err := DecodeLine(raw); err != nil || now.EngineVersion() == "" {
		t.Fatalf("今の版の起動の行から版が消えた: %s %v", raw, err)
	}
}

func TestLineKeepsTheMovedTree(t *testing.T) {
	e, err := domain.NewJudgedEntry(domain.NewStamp(5, 1, "r1/a", 2), domain.NewRun(domain.StepPublish, domain.NewTarget("a", ""), 1), domain.GateRedo, false, "")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := EncodeLine(e.WithMovedTree("7c1e").WithUsage(domain.NewMissingUsage("エージェントを起こしていない")))
	if err != nil {
		t.Fatal(err)
	}
	back, err := DecodeLine(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !back.MovedTree() || back.Tree() != "7c1e" {
		t.Fatalf("読み直すと印が消えた: %s", raw)
	}
}
