//declscope:core

package source

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
)

const conflictLimit = 8 * time.Second

func (s *Source) Conflicts(base, head string, l message.Language) boardview.PullConflicts {
	unknown := boardview.PullConflicts{Files: []boardview.ConflictFile{}}
	pinned, err := s.pinned()
	if err != nil || !commitHash.MatchString(base) || !commitHash.MatchString(head) {
		return unknown
	}
	ctx, cancel := context.WithTimeout(context.Background(), conflictLimit)
	defer cancel()
	git := func(args ...string) (string, error) {
		// WHY: git だけを止めると、git が起こした ssh などが残り、窓を開くたびに増える
		cmd := bounded.GroupCommand(ctx, "git", append([]string{"-C", pinned.Project}, args...)...)
		// WHY: 端末で起こしたボードでは、git が合言葉を聞いたまま時間切れまで止まる
		cmd.Env = append(cmd.Environ(), "GIT_TERMINAL_PROMPT=0")
		out, err := cmd.Output()
		return string(out), err
	}
	// WHY: 番号で取り、何も書き残さない指定にする。外すと、見ただけで手元の参照や記録が変わる
	if _, err := git("fetch", "--quiet", "--no-tags", "--no-write-fetch-head", "--no-auto-maintenance",
		"--no-recurse-submodules", "origin", base, head); err != nil {
		return unknown
	}
	tree, err := git("merge-tree", "--write-tree", "--name-only", "--no-messages", "-z", base, head)
	// WHY: 終了コード1は「ぶつかった」。誤りと読むと、解消する物がある時ほど調べられない
	var exit *exec.ExitError
	if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
		return unknown
	}
	out := boardview.ConflictsIn(strings.Split(strings.TrimSuffix(tree, "\x00"), "\x00")[1:])
	for i := range out.Files {
		file := &out.Files[i]
		var mine, theirs error
		file.Mine, mine = commitTitles(git, l, file.Path, "--no-merges", base+".."+head)
		file.Theirs, theirs = commitTitles(git, l, file.Path, "--first-parent", head+".."+base)
		if mine != nil || theirs != nil {
			return unknown
		}
	}
	return out
}

// WHY: 素の名で渡すと、* や [ を含む名が型として読まれ、似た名のファイルの題が混ざる
func commitTitles(git func(...string) (string, error), l message.Language, file, only, span string) ([]string, error) {
	out, err := git("log", only, "--no-show-signature", "--max-count=3", "--format=%s%x00%b%x01", span, "--", ":(literal)"+file)
	titles := []string{}
	for _, one := range strings.Split(out, "\x01") {
		if subject, body, found := strings.Cut(strings.TrimPrefix(one, "\n"), "\x00"); found {
			titles = append(titles, boardview.CommitTitle(subject, body, l))
		}
	}
	return titles, err
}
