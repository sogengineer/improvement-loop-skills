//declscope:core

package worktree

import (
	"context"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
)

const originRemote = "origin"

// WHY: 手元の main だけを見ると GitHub でのマージが取り込まれないので、origin を fetch して見る
type mainline struct {
	project string
	branch  string
	limit   time.Duration
}

func NewMainline(project, branch string, limit time.Duration) engine.MainlinePort {
	return &mainline{project: project, branch: branch, limit: limit}
}

func (m *mainline) remote(ctx context.Context) bool {
	_, err := (&git{}).run(ctx, m.project, "remote", "get-url", originRemote)
	return err == nil
}

func (m *mainline) Ref(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, m.limit)
	defer cancel()
	if m.remote(ctx) {
		return originRemote + "/" + m.branch
	}
	return m.branch
}

func (m *mainline) Fetch(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, m.limit)
	defer cancel()
	if !m.remote(ctx) {
		return nil
	}
	_, err := (&git{}).run(ctx, m.project, "fetch", "--quiet", "--no-tags", originRemote, m.branch)
	return err
}

// WHY: 券を作るたびに呼ぶので、ここで fetch すると通信待ちで券を作るのが止まる
func (m *mainline) Head() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), m.limit)
	defer cancel()
	return (&git{}).run(ctx, m.project, "rev-parse", "--verify", "--quiet", m.Ref(ctx)+"^{commit}")
}
