//declscope:core

package notice

import (
	"strings"

	"github.com/sogengineer/improvement-loop-skills/apps/desktop/application/wording"
	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardalert"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

const (
	gathered = 4
	idHead   = "loop-board:"
)

var separator = message.New("・", " · ")

type Alert struct {
	ID       string
	Title    string
	Subtitle string
	Body     string
	Hash     string
}

// WHY: 窓を使っている間は画面が同じことを知らせる。呼ぶ側は覚えを進めるので、後から出し直さない
func Of(fresh []boardalert.Notice, inUse bool, language message.Language) []Alert {
	switch {
	case inUse || len(fresh) == 0:
		return nil
	case len(fresh) >= gathered:
		return []Alert{summary(fresh, language)}
	}
	out := make([]Alert, 0, len(fresh))
	for _, n := range fresh {
		out = append(out, Alert{ID: idHead + n.Loop + ":" + n.Key, Title: wording.NoticeTitle(n.Kind).In(language),
			Subtitle: n.LoopName, Body: wording.Subject(n, language), Hash: boardalert.Hash(n)})
	}
	return out
}

// WHY: ID を固定にすると、次のまとめが前のまとめを置き換えて、前の件数が消える
func summary(fresh []boardalert.Notice, language message.Language) Alert {
	count := map[boardalert.Kind]int{}
	for _, n := range fresh {
		count[n.Kind]++
	}
	var parts []string
	for _, kind := range []boardalert.Kind{boardalert.KindTurn, boardalert.KindStopped, boardalert.KindReady} {
		if count[kind] > 0 {
			parts = append(parts, wording.Counted(kind, count[kind]).In(language))
		}
	}
	body := strings.Join(parts, separator.In(language))
	return Alert{ID: idHead + "summary:" + fresh[0].Loop + ":" + fresh[0].Key, Title: wording.AppName, Body: body}
}
