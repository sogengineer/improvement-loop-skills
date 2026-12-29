//declscope:core

package source

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/worktree"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
)

const (
	gitLimit = 10 * time.Second
	gitKept  = domain.Minute / 6
)

// WHY: 画面は数秒おきに読むので、控えないと読むたびに記録を畳み直し、git を起こす
type Source struct {
	Loop    string
	git     *gitCache
	mu      sync.Mutex
	entries []domain.Entry
	size    int64
	changed time.Time
	// WHY: git を待つ間も記録を読めるように、記録の控えと別の鍵にする
	said     sync.Mutex
	subjects map[string]string
	placing  sync.Mutex
}

// WHY: 多くのループが同じリポジトリを指すので、ループごとに控えると同じ git を何度も起こす
type gitCache struct {
	mu    sync.Mutex
	known map[[2]string]*mainline
}

type mainline struct {
	readAt     domain.Instant
	head, base string
}

var githubOrigin = regexp.MustCompile(`^(?:https://(?:[^@/]+@)?github\.com/|(?:ssh://)?git@github\.com[:/])([^/]+)/([^/]+?)(?:\.git)?/?$`)

// WHY: 読みだけの口を使う。書き手の口は読めない行を寄せて、見るだけで記録が変わる
func (s *Source) Read() (boardview.Snapshot, error) {
	pinned, err := s.pinned()
	if err != nil {
		return boardview.Snapshot{}, err
	}
	entries, git, err := s.cached()
	if err != nil {
		return boardview.Snapshot{}, err
	}
	snap := boardview.Snapshot{Entries: entries, Held: oslock.Held(oslock.RunnerLock(s.Loop)), Reviewer: pinned.Reviewer(), Inbox: inboxOf(pinned.Requests)}
	snap.MainHead, snap.PullBase = git.read(pinned.Project, pinned.MainBranch)
	if info, err := os.Stat(filepath.Join(s.Loop, "go-runner", "runner.log")); err == nil {
		snap.SignalAt = domain.Instant(info.ModTime().UnixMilli())
	}
	return snap, nil
}

func (s *Source) pinned() (settings.Settings, error) {
	pinned, err := settings.Read(settings.Pinned(s.Loop))
	if err != nil {
		err = message.Errorf("ループを始めたときの設定の写しを読めない: %w", "Cannot read the settings copy taken when the loop started: %w", err)
	}
	return pinned, err
}

// WHY: 大きさと時刻は読む前に取る。読んだ後に取ると、間に足された行を次も読まない
func (s *Source) cached() ([]domain.Entry, *gitCache, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.git == nil {
		s.git = &gitCache{}
	}
	info, statErr := os.Stat(settings.Record(s.Loop))
	if statErr == nil && s.entries != nil && info.Size() == s.size && info.ModTime().Equal(s.changed) {
		return s.entries, s.git, nil
	}
	s.entries = nil
	entries, err := entriesOf(s.Loop)
	if err == nil && statErr == nil {
		s.entries, s.size, s.changed = entries, info.Size(), info.ModTime()
	}
	return entries, s.git, err
}

func (g *gitCache) read(project, branch string) (head, base string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.known == nil {
		g.known = map[[2]string]*mainline{}
	}
	at := [2]string{project, branch}
	m := g.known[at]
	if now := clock.Now(); m == nil || now >= m.readAt.Add(gitKept) {
		m = &mainline{readAt: now, base: PullBase(project)}
		m.head, _ = worktree.NewMainline(project, branch, gitLimit).Head() // WHY: 読めなければ空で、main の取り込み待ちを出さないだけ
		g.known[at] = m
	}
	return m.head, m.base
}

// WHY: 記録を読む呼び出しを外のコマンドと同じ関数に置くと、記録の lint が止める
func entriesOf(loop string) ([]domain.Entry, error) {
	return recordfile.NewRecordReader(settings.Record(loop)).Entries()
}

// WHY: origin には認証の字が入りうるので、持ち主と名だけを取り出して組み直す
func PullBase(project string) string {
	ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
	defer cancel()
	out, err := bounded.Command(ctx, "git", "-C", project, "remote", "get-url", "origin").Output()
	m := githubOrigin.FindStringSubmatch(strings.TrimSpace(string(out)))
	if err != nil || m == nil {
		return ""
	}
	return githubBase + m[1] + "/" + m[2]
}
