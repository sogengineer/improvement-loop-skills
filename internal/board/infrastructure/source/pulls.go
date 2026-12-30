//declscope:core

package source

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
)

const (
	pullLimit = 5 * time.Second

	listFields = "number url state isDraft mergeable headRefOid baseRefName isMergeQueueEnabled changedFiles createdAt mergedAt closedAt " +
		"baseRef{target{oid ... on Commit{committedDate}}} "
	listRollup   = "commits(last:1){nodes{commit{statusCheckRollup{state}}}}"
	detailFields = listFields + "title body additions deletions "
	detailRollup = "commits(last:1){nodes{commit{statusCheckRollup{state contexts(first:100){nodes{__typename " +
		"... on CheckRun{name status conclusion} ... on StatusContext{context state}}}}}}}"
)

type GitHub struct {
	limit time.Duration
	mu    sync.Mutex
	repos map[string]*repoPulls
}

// WHY: 鍵をリポジトリごとに持たないと、1つが遅いだけでほかのリポジトリも待つ
type repoPulls struct {
	mu      sync.Mutex
	list    pullCache[boardview.Pull]
	details pullCache[boardview.PullDetail]
}

func (g *GitHub) repo(name string) *repoPulls {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.repos == nil {
		g.repos = map[string]*repoPulls{}
	}
	if g.repos[name] == nil {
		g.repos[name] = &repoPulls{list: pullCache[boardview.Pull]{}, details: pullCache[boardview.PullDetail]{}}
	}
	return g.repos[name]
}

func (g *GitHub) Pulls(repo string, numbers []int) (found []boardview.Pull, ok bool) {
	r := g.repo(repo)
	r.mu.Lock()
	defer r.mu.Unlock()
	merged := func(p boardview.Pull) bool { return p.State == pullMerged }
	return r.list.read(numbers, merged, unsure, func(ask []int) (map[int]boardview.Pull, bool) {
		return askPulls(g, repo, ask, listFields+listRollup, func(raw pullNode) (boardview.Pull, bool) { return raw.pull(repo) })
	})
}

func (g *GitHub) Details(repo string, numbers []int) (found []boardview.PullDetail, ok bool) {
	r := g.repo(repo)
	r.mu.Lock()
	defer r.mu.Unlock()
	merged := func(p boardview.PullDetail) bool { return p.State == pullMerged }
	stale := func(p boardview.PullDetail) boardview.PullDetail {
		p.Pull = unsure(p.Pull)
		return p
	}
	return r.details.read(numbers, merged, stale, func(ask []int) (map[int]boardview.PullDetail, bool) {
		return askPulls(g, repo, ask, detailFields+detailRollup, func(raw pullNode) (boardview.PullDetail, bool) { return raw.detail(repo) })
	})
}

// WHY: 聞けない間も「コンフリクトなし」のまま返すと、画面に「マージできます」が残る
func unsure(p boardview.Pull) boardview.Pull {
	if p.State == pullOpen && p.Conflict == conflictNone {
		p.Conflict = conflictUnknown
	}
	return p
}

// WHY: 控えの値を返すと、確かめた後の push やマージを見落とす
func (g *GitHub) Fresh(repo string, number int) (boardview.Pull, bool) {
	r := g.repo(repo)
	r.mu.Lock()
	defer r.mu.Unlock()
	// WHY: 聞けなかったときに控えを残すだけだと、merged の PR は書く前の本文のままになる
	r.details.expire(number)
	found, ok := askPulls(g, repo, []int{number}, listFields+listRollup, func(raw pullNode) (boardview.Pull, bool) { return raw.pull(repo) })
	pull, has := found[number]
	if !ok || !has {
		return boardview.Pull{}, false
	}
	r.list.keep(number, pull)
	delete(r.details, number)
	return pull, true
}

// WHY: 無い番号があると gh は終了コード1で終わるので、出力が読めれば読めたとする
func askPulls[T any](g *GitHub, repo string, numbers []int, fields string, read func(pullNode) (T, bool)) (map[int]T, bool) {
	owner, name, _ := strings.Cut(repo, "/")
	if !githubSlug.MatchString(repo) {
		return nil, false
	}
	asked := make([]string, 0, len(numbers))
	for _, n := range numbers {
		asked = append(asked, fmt.Sprintf("p%d:pullRequest(number:%d){...f}", n, n))
	}
	query := "query($owner:String!,$name:String!){repository(owner:$owner,name:$name){" + strings.Join(asked, " ") +
		"}} fragment f on PullRequest{" + fields + "}"
	limit := g.limit
	if limit == 0 {
		limit = pullLimit
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	out, _ := bounded.Command(ctx, "gh", "api", "graphql", "-f", "query="+query, "-f", "owner="+owner, "-f", "name="+name).Output() // WHY: 成否は出力で決める
	var answer struct {
		Data struct {
			Repository map[string]json.RawMessage `json:"repository"`
		} `json:"data"`
		Errors []struct {
			Path []any `json:"path"`
		} `json:"errors"`
	}
	if json.Unmarshal(out, &answer) != nil || answer.Data.Repository == nil {
		return nil, false
	}
	partial := map[string]bool{}
	for _, e := range answer.Errors {
		if len(e.Path) >= 3 {
			partial[fmt.Sprint(e.Path[1])] = true
		}
	}
	found := map[int]T{}
	for _, n := range numbers {
		var node pullNode
		alias := fmt.Sprintf("p%d", n)
		if json.Unmarshal(answer.Data.Repository[alias], &node) != nil || node.Number == nil || *node.Number != n {
			continue
		}
		node.partial = partial[alias]
		if value, ok := read(node); ok {
			found[n] = value
		}
	}
	return found, true
}
