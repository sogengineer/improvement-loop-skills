//declscope:core

// WHY: 出す形は文書と画面の表を作る道具と契約の見本のテストが読むので、変えると両方が壊れる
package contractcli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/stepfile"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
)

const (
	exitOK    = 0
	exitError = 1
)

type sheet struct {
	Format           int               `json:"format"`
	EntryKinds       []string          `json:"entry_kinds"`
	Outcomes         []string          `json:"outcomes"`
	Reasons          []string          `json:"reasons"`
	EscalationCauses []string          `json:"escalation_causes"`
	Instructions     []string          `json:"instructions"`
	GateDecisions    []sheetDecision   `json:"gate_decisions"`
	Steps            []sheetStep       `json:"steps"`
	RecordSamples    []json.RawMessage `json:"record_samples"`
	OrderSample      json.RawMessage   `json:"order_sample"`
	OutcomeSamples   []json.RawMessage `json:"outcome_samples"`
	AnswerSample     result.Answer     `json:"answer_sample"`
}

type sheetDecision struct {
	ID      string `json:"id"`
	Outcome string `json:"outcome"`
}

type sheetStep struct {
	ID           string `json:"id"`
	Target       string `json:"target"`
	Actor        string `json:"actor"`
	Template     string `json:"template,omitempty"`
	Tries        int    `json:"tries"`
	LeaseMinutes int    `json:"lease_minutes"`
	Back         string `json:"back,omitempty"`
}

// WHY: 引数は取らない。契約は実行ファイルに1つで、出す形を選ばせない
func Main(_ []string, stdout, stderr io.Writer) int {
	out, err := render()
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "loopctl contract: "+err.Error()) // WHY: 標準エラーに書けないときは知らせる先が無く、終了コードで伝える
		return exitError
	}
	if _, err := stdout.Write(out); err != nil {
		return exitError
	}
	return exitOK
}

func render() ([]byte, error) {
	s := sheet{Format: recordfile.LineFormat, Steps: steps(), AnswerSample: answerSample()}
	for _, k := range domain.EntryKinds() {
		s.EntryKinds = append(s.EntryKinds, string(k))
	}
	for _, o := range domain.Outcomes() {
		s.Outcomes = append(s.Outcomes, string(o))
	}
	for _, r := range domain.Reasons() {
		s.Reasons = append(s.Reasons, string(r))
	}
	for _, c := range domain.EscalationCauses() {
		s.EscalationCauses = append(s.EscalationCauses, string(c))
	}
	for _, i := range domain.Instructions() {
		s.Instructions = append(s.Instructions, string(i))
	}
	for _, d := range domain.GateDecisions() {
		outcome, _ := d.Outcome()
		s.GateDecisions = append(s.GateDecisions, sheetDecision{ID: string(d), Outcome: string(outcome)})
	}
	var err error
	if s.RecordSamples, err = recordSamples(); err != nil {
		return nil, err
	}
	if s.OrderSample, err = orderSample(); err != nil {
		return nil, err
	}
	if s.OutcomeSamples, err = outcomeSamples(); err != nil {
		return nil, err
	}
	out, err := json.MarshalIndent(s, "", " ")
	if err != nil {
		return nil, fmt.Errorf("契約の JSON を作れない: %w", err)
	}
	return append(out, '\n'), nil
}

func steps() []sheetStep {
	rows := step.Table()
	out := make([]sheetStep, 0, len(rows))
	for _, r := range rows {
		out = append(out, sheetStep{ID: string(r.ID()), Target: string(r.Target()), Actor: string(r.Actor()), Template: r.Template(),
			Tries: r.Tries(), LeaseMinutes: r.LeaseMinutes(), Back: string(r.Back())})
	}
	return out
}

// WHY: 見本は、書いた行を読み直して同じ行に戻ることを出す前に確かめる（1行の形の読み書きが食い違ったまま配らない）
func recordSamples() ([]json.RawMessage, error) {
	entries, err := sampleEntries()
	if err != nil {
		return nil, err
	}
	var out []json.RawMessage
	for _, e := range entries {
		first, err := recordfile.EncodeLine(e)
		if err != nil {
			return nil, err
		}
		back, err := recordfile.DecodeLine(first)
		if err != nil {
			return nil, err
		}
		again, err := recordfile.EncodeLine(*back)
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(first, again) {
			return nil, fmt.Errorf("記録の行の種類 %s の見本が、読み直すと同じ行に戻らない", e.Kind())
		}
		out = append(out, first)
	}
	return out, nil
}

func sampleAt(minutes int) domain.Instant {
	return domain.Instant(time.Date(2027, 1, 4, 0, minutes, 0, 0, time.UTC).UnixMilli())
}

func sampleEntries() ([]domain.Entry, error) {
	run := domain.NewRun(domain.StepImplement, domain.NewTarget("theme-a", "slice-1"), 1)
	check := domain.NewRun(domain.StepCheck, domain.NewTarget("theme-a", ""), 1)
	implemented, err := stepResultText(result.Step{Implement: sampleImplement()})
	if err != nil {
		return nil, err
	}
	judged, err := domain.NewJudgedEntry(domain.NewStamp(sampleAt(9), 1, sampleSlice, 1), run, domain.GatePass, true, implemented)
	if err != nil {
		return nil, fmt.Errorf("見本の行を作れない: %w", err)
	}
	answer, err := json.Marshal(answerSample())
	if err != nil {
		return nil, fmt.Errorf("見本の答えを作れない: %w", err)
	}
	moved, err := movedSample()
	if err != nil {
		return nil, err
	}
	return []domain.Entry{
		domain.NewLoopStartedEntry(sampleAt(0), "2.0.0", "sha256:0f3a", 1),
		domain.NewBootedEntry(sampleAt(1), false),
		domain.NewIssuedEntry(domain.NewStamp(sampleAt(2), 1, sampleSlice, 1), run, sampleAt(62)).WithSeat("sonnet", "main").
			WithPlace("/work/theme-a/slice-1", []string{"/work/theme-a/slice-1"}),
		domain.NewSpawnedEntry(domain.NewStamp(sampleAt(2), 1, sampleSlice, 1), domain.NewGroup(4242, "Mon Jan  4 00:02:00 2027")),
		judged.WithSeat("sonnet", "main").WithUsage(domain.NewUsage(1200, 340, 56000)),
		domain.NewDeferredEntry(domain.NewStamp(sampleAt(12), 1, sampleLane, 2), domain.NewRun(domain.StepReview, domain.NewTarget("theme-a", ""), 1),
			domain.UsageLimit, sampleAt(72)).WithSeat("codex", "review").WithUsage(domain.NewMissingUsage("使用量の上限で出力が無い")),
		domain.NewReapedEntry(domain.NewStamp(sampleAt(20), 1, sampleLane, 1), check, domain.LeaseExpired, false).
			WithUsage(domain.NewMissingUsage("エージェントを起こしていない")).WithNote("git push"),
		*moved,
		domain.NewCheckRanEntry(domain.NewStamp(sampleAt(15), 1, sampleLane, 1), "G1", sampleTree, true, 61000, ""),
		domain.NewAnsweredEntry(domain.NewStamp(sampleAt(30), 1, sampleLane, 0), string(answer)),
		domain.NewEscalatedEntry(domain.NewStamp(sampleAt(40), 1, sampleLane, 0), domain.LimitReached, domain.LeaseExpired, 0).
			WithNote("同じステップが5回続けて進まなかった"),
		domain.NewEscalatedEntry(domain.NewStamp(sampleAt(41), 0, "", 0), domain.UnreadableLines, "", 2),
		domain.NewInstructionEntry(domain.NewStamp(sampleAt(50), 1, sampleLane, 0), domain.Retry),
		domain.NewWokeEntry(domain.NewStamp(sampleAt(72), 1, sampleLane, 0)),
		domain.NewSteeredEntry(domain.NewStamp(sampleAt(73), 1, sampleLane, 0), "保存の間も、画面を操作できるようにする"),
	}, nil
}

func movedSample() (*domain.Entry, error) {
	const movedTree = "5d2e9a1"
	run := domain.NewRun(domain.StepPublish, domain.NewTarget("theme-a", ""), 1)
	text, err := stepResultText(result.Step{Publish: &result.Publish{Number: 12, State: "draft", Head: "1f0c3de", MainHead: "9a8b7c6", Tree: movedTree}})
	if err != nil {
		return nil, err
	}
	e, err := domain.NewJudgedEntry(domain.NewStamp(sampleAt(22), 1, sampleLane, 3), run, domain.GateRedo, false, text)
	if err != nil {
		return nil, fmt.Errorf("見本の行を作れない: %w", err)
	}
	e = e.WithUsage(domain.NewMissingUsage("エージェントを起こしていない")).WithNote("main の取り込みで木が変わった").WithMovedTree(movedTree)
	return &e, nil
}

func stepResultText(r result.Step) (string, error) {
	out, err := json.Marshal(r)
	if err != nil {
		return "", fmt.Errorf("見本の結果を作れない: %w", err)
	}
	return string(out), nil
}

func answerSample() result.Answer {
	return result.Answer{Question: "q1", Choice: "keep"}
}

func orderSample() (json.RawMessage, error) {
	order := stepfile.Order{Loop: "/loops/loop-1", Project: "/work/main", Round: 1, Lane: sampleSlice, Token: 1, Step: string(domain.StepImplement),
		Theme: "theme-a", Slice: "slice-1", Attempt: 1, Model: "sonnet", Seat: "main", Cwd: "/work/theme-a/slice-1",
		Dirs: []string{"/work/theme-a/slice-1"}, LeaseUntil: time.UnixMilli(int64(sampleAt(62))).UTC(),
		ResultPath: "/loops/loop-1/runs/r1-theme-a-slice-1/1/outcome.json"}
	first, err := stepfile.EncodeOrder(order)
	if err != nil {
		return nil, err
	}
	if _, err := stepfile.DecodeOrder(first); err != nil {
		return nil, err
	}
	return first, nil
}

func outcomeSamples() ([]json.RawMessage, error) {
	var out []json.RawMessage
	for _, o := range sampleOutcomes() {
		first, err := stepfile.EncodeOutcome(o)
		if err != nil {
			return nil, err
		}
		if _, err := stepfile.DecodeOutcome(first); err != nil {
			return nil, err
		}
		out = append(out, first)
	}
	return out, nil
}
