//declscope:core

package desktop

import (
	"context"

	"github.com/sogengineer/improvement-loop-skills/apps/desktop/application/menubar"
	"github.com/sogengineer/improvement-loop-skills/apps/desktop/application/notice"
	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardalert"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const interval = domain.Minute / 12

func (s *shell) watch(ctx context.Context) {
	seen := boardalert.Seen{}
	for {
		board := s.config.Server.BoardIn(s.config.Language)
		var fresh []boardalert.Notice
		seen, fresh = boardalert.Arrivals(seen, board)
		s.paint(menubar.Of(board, s.config.Language))
		s.alert(notice.Of(fresh, s.window.IsVisible() && s.window.IsFocused(), s.config.Language))
		if clock.Wait(ctx, interval) != nil {
			return
		}
	}
}

func (s *shell) paint(next menubar.State) {
	s.mu.Lock()
	changed := s.state.Badge != next.Badge
	s.state = next
	s.mu.Unlock()
	if !changed {
		return
	}
	s.tray.SetLabel(next.Badge)
	var err error
	if next.Badge == "" {
		err = s.dock.RemoveBadge()
	} else {
		err = s.dock.SetBadge(next.Badge)
	}
	if err != nil {
		s.say(err)
	}
}
