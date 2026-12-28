package clock

import (
	"context"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
)

type wallClock struct{}

func NewClock() application.Clock {
	return wallClock{}
}

func (wallClock) Now() domain.Instant {
	return domain.Instant(time.Now().UnixMilli())
}

func (wallClock) Sleep(ctx context.Context, d domain.Span) error {
	timer := time.NewTimer(time.Duration(d) * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
