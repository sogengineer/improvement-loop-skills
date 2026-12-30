//declscope:core

package wrap

import (
	"context"
	"strconv"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: Prepare・MergeInto は済んでいれば何もしない。そうでないと、起こし直しで同じ操作を重ねる
type WorktreePort interface {
	Prepare(ctx context.Context, cwd, branch string, from ...string) error
	Where(cwd, branch string) (string, error)
	Head(cwd string) (string, error)
	Contains(cwd, rev string) bool
	Rev(cwd, ref string) (string, error)
	Ahead(ctx context.Context, cwd, start string, exclude ...string) ([]string, error)
	CommitsSince(ctx context.Context, cwd, start string, exclude ...string) ([]string, error)
	TakenIn(ctx context.Context, cwd, start string) ([]string, error)
	KeepStart(cwd, name, rev string) (string, error)
	ChangedSince(cwd, start string) ([]string, error)
	MergeInto(ctx context.Context, cwd, from string, message ...string) (conflicts []string, err error)
	MergeApart(ctx context.Context, cwd, from, message string) (conflicts []string, err error)
	MergedTree(ctx context.Context, cwd, a, b string) (string, error)
	Exists(cwd, path string) bool
	FreeSpace(ctx context.Context, dir string) (int64, error)
	Committed(cwd, path string) bool
	Fetched(ctx context.Context, cwd, branch string) (head string, err error)
	Tree(cwd string) (string, error)
	// WHY: 手元と origin のブランチの有無。Rev は取った追跡の参照しか見ず、origin には直に聞く
	Taken(ctx context.Context, cwd, branch string) (local, remote bool, err error)
}

// WHY: Publish は PR があれば作らない。作ると、起こし直しで PR が2本になる
type PublishPort interface {
	Pull(ctx context.Context, branch string) (number int, state, head string, err error)
	Publish(ctx context.Context, branch, title, body string, existingOnly bool) (number int, err error)
	CI(ctx context.Context, sha string) (shape.CIState, error)
	FailedLog(ctx context.Context, job int64) (string, error)
	Rerun(ctx context.Context, run int64) error
}

// WHY: 出力はパスを含みうるので、終了コードだけを文から切り離して渡す
type CheckExitError int

func (e CheckExitError) Error() string { return strconv.Itoa(int(e)) }

// WHY: Guard と Lint は commit の中身を新しく展開して回す。作業の場所で回すと直す前を確かめられない
type CheckPort interface {
	Plan(ctx context.Context, cwd string) (checks []string, fullRunReason string, err error)
	Run(ctx context.Context, cwd, check string) (passed bool, took domain.Span, err error)
	Guard(ctx context.Context, commit, over string, g result.Guard) (passed bool, err error)
	Lint(ctx context.Context, commit, over string, l result.Lint) (passed bool, err error)
}

// WHY: エージェントは包みと同じ子プロセスの組で起こす。別の組だと、組を止めても残る
type AgentPort interface {
	Run(ctx context.Context, model, seat, cwd, brief string) (string, domain.Usage, error)
}

// WHY: AgentPort はエージェントを起こす口で走る間の見張りを持たず、AgentSettings は設定を書く口なので分ける
type FormalPort interface {
	// WHY: 使えないときは理由を返し、何も起こさない。until より後まで検査を走らせない
	Open(ctx context.Context, cwd, name string, until domain.Instant) (run shape.Formal, skip string)
	// WHY: 持ち主のいない残りを片付けてから、反例の出力の要約を返す。無ければ空
	Left(ctx context.Context, name string) string
}

// WHY: 後片付けは docker と ps を起こす。関数の値で持つと、依存を組む所が直に起こすと静的検査が読む
type FormalHost interface {
	Output(ctx context.Context, argv ...string) (string, error)
}

// WHY: 一時のファイルに書いてから名前を替える。直に書くと、途中で落ちたとき書きかけが残る
type OutcomePort interface {
	Write(path string, o shape.Outcome) error
}
