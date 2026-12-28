//declscope:core

package engine

import (
	"context"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: 包みが書いた結果のファイルを読む口。明けの時刻（字）は application で time を使えないので、読む側が時刻にして返す（読めなければ0）
type OutcomeReader interface {
	Read(path string) (shape.Outcome, domain.Instant, error)
}

type OrderWriter interface {
	Write(path string, o shape.Order, leaseUntil domain.Instant) error
}

type GuardPort interface {
	Install(ctx context.Context) error
}

// WHY: Fetch で手元の main の ref を進めると、対象のリポジトリの持ち主のブランチが動く
type MainlinePort interface {
	Fetch(ctx context.Context) error
	Ref(ctx context.Context) string
	Head() (string, error)
}
