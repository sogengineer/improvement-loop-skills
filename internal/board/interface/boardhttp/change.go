//declscope:core

package boardhttp

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/board/application/pullflow"
	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

const (
	pullPath     = "/pull"
	mergePath    = "/merge"
	settingsPath = "/settings"

	started    = "started"
	mergeLimit = 50
)

func (s *Server) change(path, loop string, body []byte) (int, string) {
	switch path {
	case openPath:
		return s.openOutside(body)
	case pullPath:
		return s.act(loop, body)
	case mergePath:
		return s.merge(body)
	}
	return s.settings(body)
}

func (s *Server) act(loop string, body []byte) (int, string) {
	var asked struct {
		Lane, Act string
		Pulls     []pullflow.Seen
	}
	if !decode(body, &asked) {
		return http.StatusBadRequest, refused
	}
	return answered(s.Flow.Act(loop, asked.Lane, asked.Act, asked.Pulls))
}

func answered(word string) (int, string) {
	switch word {
	case recorded:
		return http.StatusOK, word
	case string(pulls.ResultRefused):
		return http.StatusBadRequest, word
	case string(pulls.ResultClosed), string(pulls.ResultMoved), string(pulls.ResultBusy):
		return http.StatusConflict, word
	}
	return http.StatusInternalServerError, word
}

// WHY: 1つでも形が外れたら1つも始めない。一部だけ始めると、本人確認の本数と押した物がずれる
func (s *Server) merge(body []byte) (int, string) {
	var asked struct{ Items []pullflow.Request }
	if !decode(body, &asked) || len(asked.Items) == 0 || len(asked.Items) > mergeLimit {
		return http.StatusBadRequest, refused
	}
	seen := map[[2]string]bool{}
	for _, one := range asked.Items {
		key := [2]string{one.Loop, one.Lane}
		if one.Loop == "" || one.Lane == "" || len(one.Pulls) == 0 || seen[key] {
			return http.StatusBadRequest, refused
		}
		seen[key] = true
	}
	queue := s.queue()
	if !s.Flow.Begin(asked.Items) {
		return http.StatusConflict, busy
	}
	// WHY: Begin が真なら前の合図は取り出し済みで、空きがある。前の組が戻り切る前でも落とさない
	queue <- struct{}{}
	return http.StatusAccepted, started
}

func (s *Server) queue() chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.merges == nil {
		s.merges = make(chan struct{}, 1)
	}
	return s.merges
}

// WHY: 要求の context で動かすと、窓を閉じたときにマージが途中で切れる。呼ぶ側はアプリの寿命で回す
func (s *Server) RunMerges(ctx context.Context) {
	queue := s.queue()
	for {
		select {
		case <-ctx.Done():
			return
		case <-queue:
			s.Flow.Run(ctx)
		}
	}
}

func (s *Server) settings(body []byte) (int, string) {
	var asked struct{ Repo, Approve string }
	listed := func(l boardview.LoopSource) bool { return l.Loop.Repo.ID == asked.Repo }
	if !decode(body, &asked) || asked.Approve != boardview.ApproveRequired && asked.Approve != boardview.ApproveOptional ||
		strings.HasPrefix(asked.Repo, localPrefix) || !slices.ContainsFunc(s.Loops(), listed) {
		return http.StatusBadRequest, refused
	}
	return answered(s.Flow.SwitchApprove(asked.Repo, func() error {
		err := s.SetApprove(asked.Repo, asked.Approve)
		if err != nil {
			s.sayError(err)
		}
		return err
	}))
}

func held(repo string, t boardview.Theme) pullflow.Theme {
	out := pullflow.Theme{Repo: repo, Waiting: t.AwaitsMerge(), Pulling: t.Pulling}
	for _, pr := range t.PRs {
		if pr.Number != nil && (pr.State == "open" || pr.State == "draft") {
			out.Numbers = append(out.Numbers, *pr.Number)
		}
	}
	return out
}

func (s *Server) Held(loop, lane string) (pullflow.Theme, bool) {
	source, ok := s.loopOf(loop)
	if !ok {
		return pullflow.Theme{}, false
	}
	view, err := s.view(source, message.Japanese)
	if err != nil {
		return pullflow.Theme{}, false
	}
	at := slices.IndexFunc(view.Themes, func(t boardview.Theme) bool { return t.Lane == lane })
	if at < 0 {
		return pullflow.Theme{}, false
	}
	return held(source.Loop.Repo.ID, view.Themes[at]), true
}

func (s *Server) look(theme pullflow.Theme, pull *boardview.Pull) {
	if s.Flow == nil {
		pull.Blocked = string(pulls.ResultRefused)
		return
	}
	approve, blocked := s.Flow.Look(theme, *pull)
	pull.Approve, pull.Blocked = &approve, string(blocked)
}
