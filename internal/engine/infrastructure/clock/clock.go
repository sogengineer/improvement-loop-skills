//declscope:core

package clock

import (
	"context"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func Sleep(d time.Duration) {
	time.Sleep(d)
}

func Wait(ctx context.Context, span domain.Span) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Duration(span) * time.Millisecond):
		return nil
	}
}

func Now() domain.Instant {
	return domain.Instant(time.Now().UTC().UnixMilli())
}
