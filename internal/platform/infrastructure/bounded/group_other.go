//go:build !unix

//declscope:core

package bounded

import (
	"context"
)

// WHY: 配る実行ファイルは darwin と linux だけ（internal/platform）。ほかの OS でも lint で組み立てられるよう、組を分けずに起こす
func GroupCommand(ctx context.Context, name string, args ...string) *Cmd {
	return Command(ctx, name, args...)
}
