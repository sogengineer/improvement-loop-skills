//declscope:core

package boardalert

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strconv"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
)

type Kind string

const (
	KindTurn    Kind = "turn"
	KindStopped Kind = "stopped"
	KindReady   Kind = "ready"
)

type Notice struct {
	Kind       Kind
	Key        string
	Loop, Lane string
	Title      string
	LoopName   string
}

type Seen map[string][]string

// WHY: 画面のデータと同じ字。違うと、急ぎの順・完了の知らせ・前のループの扱いが画面と食い違う
const (
	roundLane  = "round"
	escalation = "escalation"
	awaiting   = "awaiting_merge"
	finished   = "finished"

	quietMillis = 3 * 24 * 60 * 60 * 1000
)

type waiting struct {
	notice Notice
	weight int
	at     int64
}

func Turns(b boardview.Board) []Notice { return turnsOf(shown(b)) }

func Ready(b boardview.Board) []Notice {
	loops := shown(b)
	out := make([]Notice, 0, len(loops))
	for _, l := range loops {
		out = append(out, readyOf(l)...)
	}
	return out
}

func Count(b boardview.Board) int {
	n := 0
	for _, l := range shown(b) {
		n += l.View.Turns
	}
	return n
}

// WHY: 前のループも見る。画面の知らせは範囲で絞らないので、ここで絞ると片方だけが知らせる
func Arrivals(seen Seen, b boardview.Board) (Seen, []Notice) {
	next := Seen{}
	maps.Copy(next, seen)
	var fresh []Notice
	for _, l := range b.Loops {
		if l.View == nil {
			continue
		}
		known, met := seen[l.Key]
		keys := []string{}
		for _, n := range append(turnsOf([]boardview.Loop{l}), readyOf(l)...) {
			if slices.Contains(keys, n.Key) {
				continue
			}
			keys = append(keys, n.Key)
			if met && !slices.Contains(known, n.Key) {
				fresh = append(fresh, n)
			}
		}
		next[l.Key] = keys
	}
	return next, fresh
}

// WHY: 画面の parseRoute が読む字。画面の formatRoute と同じ並びと変換にする
func Hash(n Notice) string {
	out := "#loop=" + component(n.Loop)
	if n.Lane != "" {
		out += "&item=" + component(n.Lane)
	}
	if n.Kind == KindReady {
		out += "&view=done"
	}
	return out
}

// WHY: url.QueryEscape は空白を + にし、! や * も変えるので、encodeURIComponent と字が食い違う
func component(text string) string {
	const digits, plain = "0123456789ABCDEF", "-_.!~*'()"
	out := make([]byte, 0, len(text))
	for i := 0; i < len(text); i++ {
		c := text[i]
		if 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || slices.Contains([]byte(plain), c) {
			out = append(out, c)
			continue
		}
		out = append(out, '%', digits[c>>4], digits[c&0x0f])
	}
	return string(out)
}

// WHY: 画面の頭の行は前のループを数えない。入れると、開いても見つからない数がメニューバーに残る
func shown(b boardview.Board) []boardview.Loop {
	var out []boardview.Loop
	for _, l := range b.Loops {
		if l.View != nil && !past(l, b) {
			out = append(out, l)
		}
	}
	slices.SortStableFunc(out, func(a, z boardview.Loop) int { return cmp.Compare(startOrder(z), startOrder(a)) })
	return out
}

// WHY: 記録が空のループは、画面ではいちばん新しい物として並ぶ
func startOrder(l boardview.Loop) int64 {
	if l.View.StartedAt == nil {
		return math.MaxInt64
	}
	return *l.View.StartedAt
}

// WHY: 画面の domain/scope.ts の isPast と同じ決まり。片方だけ変えると数が食い違う
func past(l boardview.Loop, b boardview.Board) bool {
	v := l.View
	if v.StartedAt == nil {
		return false
	}
	newer := slices.ContainsFunc(b.Loops, func(o boardview.Loop) bool {
		return o.View != nil && o.Repo.ID == l.Repo.ID && o.View.StartedAt != nil && *o.View.StartedAt > *v.StartedAt
	})
	signal := *v.StartedAt
	if v.Runner.SignalAt != nil {
		signal = *v.Runner.SignalAt
	}
	done := v.Runner.State == finished || b.Now-signal >= quietMillis
	return newer && done && !slices.ContainsFunc(v.Themes, func(t boardview.Theme) bool { return t.State == awaiting })
}

func turnsOf(loops []boardview.Loop) []Notice {
	var out []Notice
	var round, themes []waiting
	for _, l := range loops {
		if l.View.Runner.CanResume {
			why := ""
			if l.View.Runner.Why != nil {
				why = *l.View.Runner.Why
			}
			out = append(out, noticeOf(l, KindStopped, string(KindStopped), "", why))
		}
		for _, t := range l.View.RoundTurns {
			round = append(round, waitingOf(l, t, roundLane, roundTitle(t)))
		}
		for _, theme := range l.View.Themes {
			for _, t := range theme.Turns {
				themes = append(themes, waitingOf(l, t, theme.Lane, theme.Title))
			}
		}
	}
	for _, group := range [][]waiting{round, themes} {
		slices.SortStableFunc(group, func(a, z waiting) int {
			if a.weight != z.weight {
				return cmp.Compare(a.weight, z.weight)
			}
			return cmp.Compare(a.at, z.at)
		})
		for _, w := range group {
			out = append(out, w.notice)
		}
	}
	return out
}

// WHY: 鍵は対応待ちのレーン、行き先は要求のレーン。画面の turnKeys と開く先がそう分かれている
func waitingOf(l boardview.Loop, t boardview.Turn, lane, title string) waiting {
	w := waiting{notice: noticeOf(l, KindTurn, t.Lane+"@"+strconv.FormatInt(t.At, 10), lane, title), weight: 1, at: t.At}
	if t.Kind == escalation {
		w.weight = 0
	}
	return w
}

func roundTitle(t boardview.Turn) string {
	switch {
	case t.Question != nil:
		return t.Question.Title
	case t.Escalation != nil:
		return t.Escalation.Title
	}
	return ""
}

func readyOf(l boardview.Loop) []Notice {
	var out []Notice
	for _, t := range l.View.Themes {
		if t.State == awaiting {
			out = append(out, noticeOf(l, KindReady, string(KindReady)+":"+t.Lane, t.Lane, t.Title))
		}
	}
	return out
}

// WHY: 名の無いループを空にすると、どのリポジトリの知らせか分からない
func noticeOf(l boardview.Loop, kind Kind, key, lane, title string) Notice {
	name := l.Repo.Name
	if l.Name != nil {
		name = *l.Name
	}
	return Notice{Kind: kind, Key: key, Loop: l.Key, Lane: lane, Title: title, LoopName: name}
}
