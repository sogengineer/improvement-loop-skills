//declscope:core

package boardview

import (
	"slices"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: 記録と画面のデータの間の口。記録の置き方を替えても、ここより先は変えずに済む
type Snapshot struct {
	Entries  []domain.Entry
	MainHead string
	Held     bool
	SignalAt domain.Instant
	PullBase string
	// WHY: 独立の席がモデルを受けないコマンドのときの名。空なら記録のモデルが動いた物の名
	Reviewer string
	Inbox    []Queued
	// WHY: 空なら日本語。言語を渡さない呼び出しは今と同じ字になる
	Language message.Language
}

type folded struct {
	snap    Snapshot
	now     domain.Instant
	rec     domain.Record
	all     []domain.Lane
	p       progress.Progress
	survey  []step.Status
	round   int
	runner  Runner
	minutes map[domain.StepID]int
	turns   []engine.YourTurn
}

func newFolded(s Snapshot, now domain.Instant) folded {
	rec, _ := domain.FoldRecord(s.Entries)
	p := progress.FoldWith(s.Entries, engine.Readings).WithMain(s.MainHead)
	src := folded{snap: s, now: now, rec: rec, p: p, round: currentRound(p), minutes: pathMedians(s.Entries),
		survey: step.Survey(p, func(string) (bool, bool) { return false, false }), turns: engine.YourTurns(s.Entries, s.Held)}
	for _, name := range rec.Names() {
		src.all = append(src.all, rec.Lane(name))
	}
	src.runner = src.runnerView()
	return src
}

func Build(s Snapshot, now domain.Instant) View {
	src := newFolded(s, now)
	v := View{Round: src.roundView(), Runner: src.runner, RoundTurns: src.turnsOn(func(lane string) bool { return lane == progress.RoundLane(src.round) }),
		Steps: src.steps(), Figures: src.figures(), Deferred: src.deferred()}
	v.Queued, v.NextRound = src.inbox()
	v.Themes, v.Past = src.themes()
	if len(s.Entries) > 0 {
		v.StartedAt = millis(s.Entries[0].At())
	}
	v.Turns = len(v.RoundTurns)
	if v.Runner.CanResume {
		v.Turns++
	}
	for _, t := range v.Themes {
		v.Turns += len(t.Turns)
	}
	return v
}

func IntakeStarted(e domain.Entry) bool {
	return e.Kind() == domain.Issued && e.Run().Step() == domain.StepIntake
}

// WHY: 最後の受け付けより前に置いた物は拾われた扱い。出し続けると取り消せるように見える
func (s folded) inbox() (queued []Queued, nextRound bool) {
	var taken int64
	started := false
	for _, e := range s.snap.Entries {
		if IntakeStarted(e) {
			taken, started = max(taken, int64(e.At())), started || e.Round() == s.round
		}
	}
	queued = slices.DeleteFunc(append([]Queued{}, s.snap.Inbox...), func(q Queued) bool { return q.At <= taken })
	return queued, !s.p.Round(s.round).Closed() && (s.round < s.p.Rounds() || !started)
}
