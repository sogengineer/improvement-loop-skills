//declscope:core

package boardhttp

import (
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

func (s *Server) themeConflicts(loop boardview.LoopSource, theme boardview.Theme, language message.Language) boardview.ThemeConflicts {
	out := boardview.ThemeConflicts{Schema: boardview.Schema, Known: true, Pulls: []boardview.PullConflicts{}}
	repo, numbers := loop.Loop.Repo.ID, prNumbers(theme)
	if len(numbers) == 0 || strings.HasPrefix(repo, localPrefix) {
		return out
	}
	found, fresh := s.GitHub.Pulls(repo, numbers)
	out.Known = fresh && len(found) == len(numbers) && loop.Conflicts != nil
	for _, p := range found {
		if out.Known && p.State == string(pulls.StateOpen) && p.Conflict == string(pulls.ConflictFound) {
			one := loop.Conflicts(p.BaseHead, p.Head, language)
			one.Number, one.MovedAt = p.Number, p.BaseAt
			out.Pulls = append(out.Pulls, one)
		}
	}
	return out
}
