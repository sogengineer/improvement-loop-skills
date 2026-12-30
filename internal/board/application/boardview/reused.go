//declscope:core

package boardview

import (
	"slices"
	"sync"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: 画面は数秒おきに全部のループを読むので、止まったループを毎回畳み直すと数が増えるほど遅くなる
type Reused struct {
	mu   sync.Mutex
	kept map[message.Language]kept
}

// WHY: 言語ごとに分けないと、切り替えた後も前の言語の View が返る
type kept struct {
	snap Snapshot
	view *View
}

// WHY: ランナーが動いている View は今の時刻で変わる。返した View は共有するので書き換えない
func (r *Reused) View(s Snapshot, now domain.Instant) *View {
	key := message.Japanese
	if s.Language == message.English {
		key = message.English
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if last := r.kept[key]; last.view != nil && !s.Held && !last.snap.Held && unchanged(last.snap, s) {
		return last.view
	}
	if r.kept == nil {
		r.kept = map[message.Language]kept{}
	}
	v := Build(s, now)
	r.kept[key] = kept{snap: s, view: &v}
	return &v
}

// WHY: 記録の口は、ファイルが変わらなければ同じ並びを返すので、中身を比べない
func unchanged(a, b Snapshot) bool {
	return a.MainHead == b.MainHead && a.SignalAt == b.SignalAt && a.PullBase == b.PullBase && slices.Equal(a.Inbox, b.Inbox) &&
		len(a.Entries) == len(b.Entries) && (len(a.Entries) == 0 || &a.Entries[0] == &b.Entries[0])
}
