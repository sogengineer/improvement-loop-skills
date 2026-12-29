//declscope:core

package boardhttp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

const (
	talkPath  = "/talk"
	talkLimit = 3 * time.Minute
	late      = "late"
)

type talkAsked struct {
	Lane  string           `json:"lane"`
	Talk  *json.RawMessage `json:"talk"`
	Draft *json.RawMessage `json:"draft"`
}

// WHY: 会話は下書きを返すだけ。Run・Place・Cancel を呼ぶと、人が「追加する」を押す前に届く
func (s *Server) talk(screen context.Context, loop boardview.LoopSource, body []byte, language message.Language) (int, any) {
	var asked talkAsked
	if !decode(body, &asked) || asked.Talk == nil || asked.Draft == nil || loop.Talk == nil || !loop.Loop.Talks {
		return http.StatusBadRequest, said(refused)
	}
	kept := s.of(loop.Loop.Key)
	if !kept.talking.TryLock() {
		return http.StatusConflict, said(busy)
	}
	defer kept.talking.Unlock()
	snap, err := loop.Read()
	if err != nil {
		return http.StatusServiceUnavailable, said(failed)
	}
	now := s.Now()
	snap.Language = language
	about := struct {
		talkAsked
		Language message.Language       `json:"language"`
		Loop     *boardview.View        `json:"loop"`
		Request  *boardview.ThemeDetail `json:"request"`
	}{talkAsked: asked, Language: language, Loop: kept.view.View(snap, now)}
	if asked.Lane != "" {
		detail, ok := boardview.Detail(snap, now, asked.Lane, loop.Subjects)
		if !ok {
			return http.StatusNotFound, said(refused)
		}
		about.Request = &detail
	}
	line, _ := json.Marshal(about) // WHY: 欄は読めた JSON と画面へ配る型だけなので、失敗しない
	ctx, cancel := context.WithTimeout(screen, talkLimit)
	defer cancel()
	reply, err := loop.Talk(ctx, line)
	switch {
	case err == nil:
		return http.StatusOK, json.RawMessage(reply)
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return http.StatusGatewayTimeout, said(late)
	}
	return http.StatusBadGateway, map[string]string{"result": failed, "why": message.FromError(err).In(language)}
}
