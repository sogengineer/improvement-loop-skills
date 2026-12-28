//declscope:core

package source

import (
	"context"
	"encoding/json"
	"regexp"
	"sync"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	githubLimit = 3 * time.Second
	githubKept  = 60 * domain.Minute
	githubRetry = 10 * domain.Minute
)

// WHY: - で始まる名は gh が引数の指定として読む
var githubSlug = regexp.MustCompile(`^[A-Za-z0-9_.][A-Za-z0-9_.-]*/[A-Za-z0-9_.-]+$`)

func ValidRepo(repo string) bool { return githubSlug.MatchString(repo) }

type githubNames struct {
	// WHY: nil なら gh に聞く。試験が実時間とプロセスの起動の速さに頼らないように差し替える
	ask   func(ctx context.Context, slug string) (string, bool)
	mu    sync.Mutex
	known map[string]*githubName
}

type githubName struct {
	full  string
	until domain.Instant
}

// WHY: origin は名を替える前の字のままになる。聞けないときに毎回待つと、画面の読みが遅くなる
func (g *githubNames) of(ctx context.Context, slug string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	k := g.known[slug]
	if k != nil && clock.Now() < k.until {
		return k.full
	}
	// WHY: 聞いていないのに失敗と数えると、聞けるリポジトリの名が10分古いままになる
	if ctx.Err() != nil && k != nil {
		return k.full
	}
	if ctx.Err() != nil {
		return slug
	}
	// WHY: 聞き直せない間に origin の名へ戻すと、名で結んだプロジェクトの割り当てが外れる
	if k == nil {
		k = &githubName{full: slug}
	}
	k.until = clock.Now().Add(githubRetry)
	ask := g.ask
	if ask == nil {
		ask = viewRepo
	}
	if full, ok := ask(ctx, slug); ok {
		k.full, k.until = full, clock.Now().Add(githubKept)
	}
	if g.known == nil {
		g.known = map[string]*githubName{}
	}
	g.known[slug] = k
	return k.full
}

func viewRepo(ctx context.Context, slug string) (string, bool) {
	if !githubSlug.MatchString(slug) {
		return "", false
	}
	out, err := bounded.Command(ctx, "gh", "repo", "view", slug, "--json", "nameWithOwner").Output()
	var answer struct{ NameWithOwner string }
	if err != nil || json.Unmarshal(out, &answer) != nil || !githubSlug.MatchString(answer.NameWithOwner) {
		return "", false
	}
	return answer.NameWithOwner, true
}
