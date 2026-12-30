//declscope:core

package source

import "github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"

// WHY: 一度に読めるのは100件まで。超えたら履歴は確かめられないとし、無かったことにしない
const bodyFields = "number state body headRefOid createdAt repository{isPrivate} " +
	"userContentEdits(first:100){pageInfo{hasNextPage} nodes{id createdAt editor{... on User{isViewer}}}}"

// WHY: 一覧と中身の控えに入れない。控えた本文を返すと、間に入った直しを見落とす
func (g *GitHub) PullBody(repo string, number int) (pulls.VideoBody, bool) {
	r := g.repo(repo)
	r.mu.Lock()
	defer r.mu.Unlock()
	found, ok := askPulls(g, repo, []int{number}, bodyFields, pullNode.body)
	body, has := found[number]
	return body, ok && has
}
