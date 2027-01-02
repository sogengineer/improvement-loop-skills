package main

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/interface/enginecli"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/interface/runnercli"
)

//declscope:shared
func runRunner(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	return runnercli.Main(args, stdout, stderr, runnerChooseEngine)
}

//declscope:shared(test)
func runnerChooseEngine(config string) (runnercli.GoEngine, bool, error) {
	written, err := settings.Read(config)
	if err != nil {
		return runnercli.GoEngine{}, false, err
	}
	spoken := enginecli.Spoken(written)
	loop, e, ok, err := enginecli.Open(config)
	// WHY: ここで誤りや未開始にすると、ランナーが版の固定まで進めず、その版の実行ファイルへ入れ替われない
	if errors.Is(err, recordfile.ErrRecordOtherFormat) {
		return runnercli.GoEngine{Loop: loop, Language: spoken}, true, nil
	}
	if err != nil || !ok {
		return runnercli.GoEngine{Language: spoken}, false, err
	}
	s, err := settings.Read(settings.Pinned(loop))
	if err != nil {
		return runnercli.GoEngine{Language: spoken}, false, err
	}
	leases := map[domain.StepID]time.Duration{domain.StepCheck: time.Duration(s.CheckLeaseSeconds) * time.Second,
		domain.StepPublish: time.Duration(s.PublishLeaseSeconds) * time.Second}
	// WHY: 形式検証の上限30分の前後に、設計を読む時間と直して返す時間を残す
	if s.FormalCheck {
		leases[domain.StepDesign] = time.Hour
	}
	return runnercli.GoEngine{Loop: loop, Engine: runnerEngineOf{e: e}, Project: s.Project, Worktrees: s.Worktrees, Leases: leases, Notice: s.Notice,
		CheckSlots: s.CheckSlots, Baseline: s.BaselineCheck && s.CheckCommand != "", Language: spoken}, true, nil
}

type runnerEngineOf struct{ e *engine.Engine }

var _ application.EnginePort = runnerEngineOf{}

func (g runnerEngineOf) InstallGuards(ctx context.Context) error { return g.e.InstallGuards(ctx) }

func (g runnerEngineOf) Tickets(entries []domain.Entry, now domain.Instant) ([]engine.Ticket, error) {
	return g.e.Tickets(entries, now)
}

func (g runnerEngineOf) Order(t engine.Ticket, token int64, leaseUntil domain.Instant) (string, string, error) {
	return g.e.Order(t, token, leaseUntil)
}

func (g runnerEngineOf) Record(ctx context.Context, entries []domain.Entry, lane string, token int64, resultPath string) ([]domain.Entry, error) {
	return g.e.Record(ctx, entries, lane, token, resultPath)
}

func (g runnerEngineOf) HandOver(end domain.Entry, seat string) domain.Entry {
	return g.e.HandOver(end, seat)
}

func (g runnerEngineOf) Follow(ctx context.Context, entries []domain.Entry, now domain.Instant) engine.Follow {
	return g.e.Follow(ctx, entries, now)
}
