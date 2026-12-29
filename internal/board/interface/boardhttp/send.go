//declscope:core

package boardhttp

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/interface/runnercli"
)

const (
	recorded   = "recorded"
	gone       = "gone"
	busy       = "busy"
	notStarted = "not_started"
	failed     = "failed"
	refused    = "refused"

	answerPath   = "/answer"
	instructPath = "/instruct"
	restartPath  = "/restart"

	textLimit  = 2000
	titleLimit = 120

	steerPath   = "/steer"
	requestPath = "/request"
	noRound     = "no_round"
)

type order struct {
	args  []string
	open  func(boardview.View) bool
	fresh bool
}

func canResume(v boardview.View) bool { return v.Runner.CanResume }
func canHalt(v boardview.View) bool   { return v.Runner.CanHalt }

// WHY: 問いの記号は次の問いでも同じになりうる。起きた時刻も照らさないと、古い画面の答えが次の問いに入る
func turnOf(lane string, at int64) func(boardview.View) bool {
	return func(v boardview.View) bool {
		turns := v.RoundTurns
		for _, t := range v.Themes {
			turns = append(turns, t.Turns...)
		}
		return slices.ContainsFunc(turns, func(t boardview.Turn) bool { return t.Lane == lane && t.At == at })
	}
}

// WHY: 値は = でつなぐ。離すと、- で始まる字が別の引数として読まれる
func orderOf(path, config string, body []byte) (order, bool) {
	switch path {
	case answerPath:
		var a struct {
			Lane, Question, Choice, Text string
			At                           int64
		}
		ok := decode(body, &a) && a.Lane != "" && a.Question != "" && a.Choice != "" && a.At > 0 && utf8.RuneCountInString(a.Text) <= textLimit
		return order{args: []string{"answer", "--config=" + config, "--lane=" + a.Lane, "--question=" + a.Question, "--choice=" + a.Choice, "--text=" + a.Text},
			open: turnOf(a.Lane, a.At), fresh: true}, ok
	case instructPath:
		var i struct {
			Instruction, Lane string
			At                int64
		}
		if !decode(body, &i) {
			return order{}, false
		}
		args := []string{"runner", "instruct", "--config=" + config}
		switch domain.Instruction(i.Instruction) {
		case domain.Halt:
			return order{args: append(args, i.Instruction), open: canHalt}, i.Lane == "" && i.At == 0
		case domain.Retry, domain.Abandon:
			return order{args: append(args, "--lane="+i.Lane, i.Instruction), open: turnOf(i.Lane, i.At), fresh: true}, i.Lane != "" && i.At > 0
		}
		return order{}, false
	}
	return order{args: []string{"runner", "resume", "--config=" + config}, open: canResume, fresh: true}, decode(body, &struct{}{})
}

func decode(body []byte, into any) bool {
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	if d.Decode(into) != nil {
		return false
	}
	_, err := d.Token()
	return errors.Is(err, io.EOF)
}

func (s *Server) send(path string, loop boardview.LoopSource, body []byte) (int, string) {
	switch path {
	case steerPath:
		return s.steer(loop, body)
	case requestPath:
		return s.request(loop, body)
	}
	o, ok := orderOf(path, loop.Config, body)
	if !ok {
		return http.StatusBadRequest, refused
	}
	if path == restartPath {
		kept := s.of(loop.Loop.Key)
		if !kept.resuming.TryLock() {
			return http.StatusConflict, busy
		}
		defer kept.resuming.Unlock()
	}
	if o.fresh {
		v, err := s.view(loop, message.Japanese)
		if err != nil {
			return http.StatusInternalServerError, failed
		}
		if !o.open(*v) {
			return http.StatusConflict, gone
		}
	}
	switch code := s.Run(o.args...); {
	case code == 0:
		return http.StatusOK, recorded
	case path == restartPath && code == runnercli.ExitResumeNotStarted:
		return http.StatusInternalServerError, notStarted
	}
	if v, err := s.view(loop, message.Japanese); err == nil && !o.open(*v) {
		return http.StatusConflict, gone
	}
	return http.StatusInternalServerError, failed
}

func (s *Server) steer(loop boardview.LoopSource, body []byte) (int, string) {
	var asked struct{ Lane, Text string }
	if !decode(body, &asked) || asked.Lane == "" {
		return http.StatusBadRequest, refused
	}
	check := func() (engine.SteerRefusal, error) {
		snap, err := loop.Read()
		return engine.CheckSteer(snap.Entries, asked.Lane, asked.Text), err
	}
	why, err := check()
	if err == nil && why == "" {
		if s.Run("steer", "--config="+loop.Config, "--lane="+asked.Lane, "--text="+asked.Text) == 0 {
			return http.StatusOK, recorded
		}
		// WHY: 確かめと記録の間に公開が始まることがあるので、読み直して断る訳を引く
		why, err = check()
	}
	switch {
	case err != nil || why == "":
		return http.StatusInternalServerError, failed
	case why == engine.SteerEmpty || why == engine.SteerLong:
		return http.StatusBadRequest, string(why)
	}
	return http.StatusConflict, string(why)
}

func (s *Server) request(loop boardview.LoopSource, body []byte) (int, string) {
	var asked struct{ Title, Body, Cancel string }
	ok := decode(body, &asked)
	title := strings.TrimSpace(asked.Title)
	act, shut := func() error { return loop.Place(title, asked.Body) }, noRound
	open := func(v boardview.View) bool { return v.NextRound }
	if name := asked.Cancel; name != "" {
		ok = ok && asked.Title == "" && asked.Body == "" && boardview.RequestName(name)
		act, shut = func() error { return loop.Cancel(name) }, gone
		open = func(v boardview.View) bool {
			return slices.ContainsFunc(v.Queued, func(q boardview.Queued) bool { return q.Name == name })
		}
	} else {
		ok = ok && title != "" && utf8.RuneCountInString(title) <= titleLimit && !strings.ContainsAny(asked.Title, "\r\n") &&
			utf8.RuneCountInString(asked.Body) <= textLimit
	}
	if !ok {
		return http.StatusBadRequest, refused
	}
	from := s.Now()
	switch v, err := s.view(loop, message.Japanese); {
	case err != nil:
		return http.StatusInternalServerError, failed
	case !open(*v):
		return http.StatusConflict, shut
	}
	switch err := act(); {
	case errors.Is(err, fs.ErrNotExist):
		return http.StatusConflict, gone
	case err != nil:
		s.sayError(err)
		return http.StatusInternalServerError, failed
	}
	if asked.Cancel != "" && intakeMayHaveRead(loop, from, s.Now()) {
		return http.StatusConflict, gone
	}
	return http.StatusOK, recorded
}

// WHY: 確かめてから外すまでに起動した受け付けは、もう読んでいることがある。読み直せないときも、取り消せたと言い切らない
func intakeMayHaveRead(loop boardview.LoopSource, from, until domain.Instant) bool {
	snap, err := loop.Read()
	return err != nil || slices.ContainsFunc(snap.Entries, func(e domain.Entry) bool {
		return boardview.IntakeStarted(e) && from <= e.At() && e.At() <= until
	})
}
