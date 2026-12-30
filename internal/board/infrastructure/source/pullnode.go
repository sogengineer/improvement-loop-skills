//declscope:core

package source

import (
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
)

const (
	pullOpen   = string(pulls.StateOpen)
	pullMerged = string(pulls.StateMerged)
	pullClosed = string(pulls.StateClosed)

	conflictNone    = string(pulls.ConflictNone)
	conflictFound   = string(pulls.ConflictFound)
	conflictUnknown = string(pulls.ConflictUnknown)

	runPassed  = string(pulls.ChecksPassed)
	runFailed  = string(pulls.ChecksFailed)
	runRunning = string(pulls.ChecksRunning)
	runNone    = string(pulls.ChecksNone)
	runUnknown = string(pulls.ChecksUnknown)
)

// WHY: 欠けた欄を 0 や空の字で出さないように、必ず要る欄はポインタで読んで有無を確かめる
type pullNode struct {
	Number       *int       `json:"number"`
	URL          *string    `json:"url"`
	State        string     `json:"state"`
	IsDraft      *bool      `json:"isDraft"`
	Mergeable    *string    `json:"mergeable"`
	HeadRefOid   *string    `json:"headRefOid"`
	BaseRefName  *string    `json:"baseRefName"`
	Queue        *bool      `json:"isMergeQueueEnabled"`
	ChangedFiles *int       `json:"changedFiles"`
	CreatedAt    *time.Time `json:"createdAt"`
	MergedAt     *time.Time `json:"mergedAt"`
	ClosedAt     *time.Time `json:"closedAt"`
	Title        *string    `json:"title"`
	Body         *string    `json:"body"`
	Additions    *int       `json:"additions"`
	Deletions    *int       `json:"deletions"`
	BaseRef      *struct {
		Target struct {
			Oid           string     `json:"oid"`
			CommittedDate *time.Time `json:"committedDate"`
		} `json:"target"`
	} `json:"baseRef"`
	Commits struct {
		Nodes []struct {
			Commit struct {
				Rollup *rollupNode `json:"statusCheckRollup"`
			} `json:"commit"`
		} `json:"nodes"`
	} `json:"commits"`
	Repository *struct {
		IsPrivate bool `json:"isPrivate"`
	} `json:"repository"`
	Edits *struct {
		PageInfo struct {
			HasNextPage bool `json:"hasNextPage"`
		} `json:"pageInfo"`
		Nodes []struct {
			ID        string     `json:"id"`
			CreatedAt *time.Time `json:"createdAt"`
			Editor    *struct {
				IsViewer bool `json:"isViewer"`
			} `json:"editor"`
		} `json:"nodes"`
	} `json:"userContentEdits"`
	partial bool
}

func (n pullNode) body() (pulls.VideoBody, bool) {
	states := map[string]string{"OPEN": pullOpen, "MERGED": pullMerged, "CLOSED": pullClosed}
	state, known := states[n.State]
	if !known || n.Body == nil || n.HeadRefOid == nil {
		return pulls.NewVideoBody("", "", "", false, nil), false
	}
	// WHY: 答えが無いときは公開とする。非公開と言い切ると、見ないまま上げられる
	private := n.Repository != nil && n.Repository.IsPrivate
	var history []pulls.VideoEdit
	if n.Edits != nil && !n.partial && !n.Edits.PageInfo.HasNextPage {
		history = []pulls.VideoEdit{}
		born := 0
		for _, edit := range n.Edits.Nodes {
			// WHY: 作ったときの行は最初の直しで増える。数えると、直した人がいないのに知らせる
			if edit.CreatedAt != nil && n.CreatedAt != nil && edit.CreatedAt.Equal(*n.CreatedAt) {
				born++
				continue
			}
			mine := edit.Editor != nil && edit.Editor.IsViewer
			history = append(history, pulls.NewVideoEdit(edit.ID, mine))
		}
		// WHY: 作成と同じ秒の行が2つあると作成の行を選べず、除くと別の人の直しを見落とす
		if born > 1 {
			history = nil
		}
	}
	return pulls.NewVideoBody(*n.Body, *n.HeadRefOid, pulls.State(state), private, history), true
}

type rollupNode struct {
	State    string `json:"state"`
	Contexts struct {
		Nodes []contextNode `json:"nodes"`
	} `json:"contexts"`
}

type contextNode struct {
	Type       string `json:"__typename"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	Context    string `json:"context"`
	State      string `json:"state"`
}

func (n pullNode) pull(repo string) (boardview.Pull, bool) {
	states := map[string]string{"OPEN": pullOpen, "MERGED": pullMerged, "CLOSED": pullClosed}
	state, known := states[n.State]
	if !known || n.URL == nil || n.IsDraft == nil || n.Mergeable == nil || n.HeadRefOid == nil || n.ChangedFiles == nil ||
		n.BaseRefName == nil || *n.BaseRefName == "" || n.Queue == nil || n.CreatedAt == nil || len(n.Commits.Nodes) == 0 {
		return boardview.Pull{}, false
	}
	out := boardview.Pull{Repo: repo, Number: *n.Number, URL: *n.URL, State: state, Draft: *n.IsDraft,
		Conflict: conflictNone, Checks: n.checks(), Head: *n.HeadRefOid, Base: *n.BaseRefName, Queue: *n.Queue, Files: *n.ChangedFiles, OpenedAt: n.CreatedAt.UnixMilli()}
	if state == pullOpen {
		out.Conflict = conflictOf(*n.Mergeable)
	}
	// WHY: 取り込む先のブランチは消えうる。必ず要る欄にすると、その PR が画面から消える
	if ref := n.BaseRef; ref != nil && ref.Target.CommittedDate != nil {
		at := ref.Target.CommittedDate.UnixMilli()
		out.BaseHead, out.BaseAt = ref.Target.Oid, &at
	}
	ended := n.MergedAt
	if ended == nil {
		ended = n.ClosedAt
	}
	if ended != nil {
		at := ended.UnixMilli()
		out.EndedAt = &at
	}
	return out, true
}

func conflictOf(mergeable string) string {
	switch mergeable {
	case "MERGEABLE":
		return conflictNone
	case "CONFLICTING":
		return conflictFound
	}
	return conflictUnknown
}

func (n pullNode) checks() string {
	rollup := n.Commits.Nodes[0].Commit.Rollup
	if rollup == nil {
		if n.partial {
			return runUnknown // WHY: 欄を返せないだけの PR を「検査なし」にすると、落ちていてもマージできると出る
		}
		return runNone
	}
	switch rollup.State {
	case "SUCCESS":
		return runPassed
	case "FAILURE", "ERROR":
		return runFailed
	}
	return runRunning
}

func (n pullNode) detail(repo string) (boardview.PullDetail, bool) {
	pull, ok := n.pull(repo)
	if !ok || n.Title == nil || n.Body == nil || n.Additions == nil || n.Deletions == nil {
		return boardview.PullDetail{}, false
	}
	out := boardview.PullDetail{Pull: pull, Title: *n.Title, Body: *n.Body, Additions: *n.Additions, Deletions: *n.Deletions, Runs: []boardview.CheckRun{}}
	if rollup := n.Commits.Nodes[0].Commit.Rollup; rollup != nil {
		for _, c := range rollup.Contexts.Nodes {
			switch c.Type {
			case "CheckRun":
				out.Runs = append(out.Runs, boardview.CheckRun{Name: c.Name, State: checkRunState(c.Status, c.Conclusion)})
			case "StatusContext":
				out.Runs = append(out.Runs, boardview.CheckRun{Name: c.Context, State: statusState(c.State)})
			}
		}
	}
	return out, true
}

// WHY: エンジンの公開の合否と食い違うと、エンジンが通した検査がボードでは落ちて見える
func checkRunState(status, conclusion string) string {
	if status != "COMPLETED" {
		return runRunning
	}
	switch conclusion {
	case "SUCCESS", "NEUTRAL", "SKIPPED":
		return runPassed
	}
	return runFailed
}

func statusState(state string) string {
	switch state {
	case "SUCCESS":
		return runPassed
	case "PENDING", "EXPECTED":
		return runRunning
	}
	return runFailed
}
