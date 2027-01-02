//declscope:core

package application

import (
	"context"
	"io"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	runnerdomain "github.com/sogengineer/improvement-loop-skills/internal/runner/domain"
)

// WHY: Record は行を返すだけにする。中で進みを数えると、書く前に落ちたときステップが失われる
type EnginePort interface {
	InstallGuards(ctx context.Context) error
	Tickets(entries []domain.Entry, now domain.Instant) ([]engine.Ticket, error)
	Order(t engine.Ticket, token int64, leaseUntil domain.Instant) (orderPath, resultPath string, err error)
	Record(ctx context.Context, entries []domain.Entry, lane string, token int64, resultPath string) ([]domain.Entry, error)
	HandOver(end domain.Entry, seat string) domain.Entry
	Follow(ctx context.Context, entries []domain.Entry, now domain.Instant) engine.Follow
}

type LaunchSpec struct {
	Lane   string
	Cwd    string
	Token  int64
	Answer bool
	Order  string
	Result string
	Slot   io.Closer
}

// WHY: 子は合図（Release）を受けるまで何もしない。合図の前にランナーが死ねば、子は始めずに終わる（仕様の Spawn・HeldExits）
type ProcessPort interface {
	StartHeld(spec LaunchSpec) (Child, error)
	StopGroup(g domain.Group) (bool, error)
}

type Child interface {
	Token() int64
	Group() domain.Group
	Release() error
	Ended() (ChildEnd, bool)
}

type ChildEnd struct {
	ReplyWritten bool
	Usage        domain.Usage
	Tail         string
}

// WHY: 聞けないのに空きとみなすと、居残りのいる worktree で次を起こすので、誤りを返す
type OccupancyPort interface {
	Occupants(dirs []string) ([]string, error)
}

type PreflightPort interface {
	Try(ctx context.Context, op runnerdomain.PreflightOperation) error
}

type Clock interface {
	Now() domain.Instant
	Sleep(ctx context.Context, d domain.Span) error
}

type LogPort interface {
	Line(text string)
}

type NoticePort interface {
	Notify(t Turn) error
}

type Turn = engine.YourTurn

type BinaryPort interface {
	Replaced() bool
}
