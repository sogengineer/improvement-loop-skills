package worker

import (
	"context"
	"time"
)

func Later(f func()) {
	time.AfterFunc(0, f)
}

func OnDone(ctx context.Context, f func()) {
	context.AfterFunc(ctx, f)
}
