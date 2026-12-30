//declscope:core

package boardhttp

import (
	"slices"
	"strings"

	"golang.org/x/sync/errgroup"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/board/application/pullflow"
	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
)

const (
	localPrefix = "local:"
	repoAsks    = 8

	themePath      = "/theme.json"
	themePullsPath = "/pull.json"
	conflictPath   = "/conflict.json"
)

type wanted struct {
	loop, lane, repo string
	number           int
	theme            pullflow.Theme
}

type repoAnswer struct {
	found map[int]boardview.Pull
	ok    bool
}

func openPulls(board boardview.Board) []wanted {
	var out []wanted
	for _, l := range board.Loops {
		if l.View == nil || strings.HasPrefix(l.Repo.ID, localPrefix) {
			continue
		}
		for _, t := range l.View.Themes {
			theme := held(l.Repo.ID, t)
			for _, number := range theme.Numbers {
				out = append(out, wanted{loop: l.Key, lane: t.Lane, repo: l.Repo.ID, number: number, theme: theme})
			}
		}
	}
	return out
}

func (s *Server) pulls() boardview.Pulls {
	list := openPulls(s.Board())
	var repos []string
	numbers := map[string][]int{}
	for _, one := range list {
		if numbers[one.repo] == nil {
			repos = append(repos, one.repo)
		}
		if !slices.Contains(numbers[one.repo], one.number) {
			numbers[one.repo] = append(numbers[one.repo], one.number)
		}
	}
	answers := s.askRepos(repos, numbers)
	out := boardview.Pulls{Schema: boardview.Schema, Pulls: []boardview.LoopPull{}, Unknown: []string{}, CanMerge: s.Flow != nil}
	if s.Flow != nil {
		out.Merging = s.Flow.Merging()
	}
	for i, repo := range repos {
		if !answers[i].ok {
			out.Unknown = append(out.Unknown, repo)
		}
	}
	var themes []pullflow.Theme
	for _, one := range list {
		if pull, has := answers[slices.Index(repos, one.repo)].found[one.number]; has {
			out.Pulls = append(out.Pulls, boardview.LoopPull{Loop: one.loop, Lane: one.lane, Pull: pull})
			themes = append(themes, one.theme)
		}
	}
	s.lookAll(len(themes), func(i int) { s.look(themes[i], &out.Pulls[i].Pull) })
	return out
}

// WHY: Look は指紋を聞きに行くことがある。順に呼ぶと、1つの読みが PR の数だけ延びる
func (s *Server) lookAll(count int, look func(i int)) {
	var all errgroup.Group
	all.SetLimit(repoAsks)
	for i := 0; i < count; i++ {
		i := i
		all.Go(func() error {
			look(i)
			return nil
		})
	}
	if err := all.Wait(); err != nil {
		s.sayError(err)
	}
}

// WHY: 順に聞くと、聞けないリポジトリの数だけ時間切れが積み重なる
func (s *Server) askRepos(repos []string, numbers map[string][]int) []repoAnswer {
	answers := make([]repoAnswer, len(repos))
	s.lookAll(len(repos), func(i int) {
		found, ok := s.GitHub.Pulls(repos[i], numbers[repos[i]])
		answers[i] = repoAnswer{found: map[int]boardview.Pull{}, ok: ok}
		for _, p := range found {
			answers[i].found[p.Number] = p
		}
	})
	return answers
}

func prNumbers(theme boardview.Theme) []int {
	var numbers []int
	for _, pr := range theme.PRs {
		if pr.Number != nil {
			numbers = append(numbers, *pr.Number)
		}
	}
	return numbers
}

func (s *Server) themePulls(repo string, theme boardview.Theme) boardview.ThemePulls {
	out := boardview.ThemePulls{Schema: boardview.Schema, Pulls: []boardview.PullDetail{}, Unknown: []string{}}
	numbers := prNumbers(theme)
	if len(numbers) == 0 || strings.HasPrefix(repo, localPrefix) {
		return out
	}
	found, ok := s.GitHub.Details(repo, numbers)
	out.Pulls = append(out.Pulls, found...)
	for i := range out.Pulls {
		out.Pulls[i].Video, _ = pulls.VideoIn(out.Pulls[i].Body)
		if pulls.VideoMarked(out.Pulls[i].Body) != "" {
			out.Pulls[i].VideoMark = pullflow.VideoSeen(out.Pulls[i].Body)
		}
	}
	of := held(repo, theme)
	s.lookAll(len(out.Pulls), func(i int) { s.look(of, &out.Pulls[i].Pull) })
	if !ok {
		out.Unknown = append(out.Unknown, repo)
	}
	return out
}
