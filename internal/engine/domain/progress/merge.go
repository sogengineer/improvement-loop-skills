//declscope:core

package progress

import (
	"strconv"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: テーマの進みを使い回すと閉じたレーンを開け直すことになるので、取り込みは別に持つ
type Merge struct {
	id          string
	fix         bool
	version     int
	checked     int
	checkedTree string
	closed      bool
}

func (m Merge) ID() string          { return m.id }
func (m Merge) Fix() bool           { return m.fix }
func (m Merge) TreeChanged() bool   { return m.version > m.checked }
func (m Merge) CheckedTree() string { return m.checkedTree }

const (
	stateDraft  = "draft"
	stateOpen   = "open"
	stateMerged = "merged"
	stateClosed = "closed"
)

func MainID(n int) string { return domain.ThemeMainPrefix + strconv.Itoa(n) }

func IsMainID(id string) bool { return strings.HasPrefix(id, domain.ThemeMainPrefix) }

func (t Theme) Merge() (Merge, bool) {
	if n := len(t.merges); n > 0 && !t.merges[n-1].closed {
		return *t.merges[n-1], true
	}
	return Merge{}, false
}

// WHY: まだ行の無い取り込みの木を空にすると検査していない扱いになるので、テーマの検査の木を入れる
func (t Theme) MergeOf(id string) Merge {
	if m, ok := t.Merge(); ok && m.id == id {
		return m
	}
	return Merge{id: id, checkedTree: t.checkedTree}
}

// WHY: マージ済み・閉じた PR にも取り込みを起こさないと、記録で開いたまま残り追い続ける
func (t Theme) NextMerge(main, pulled string) (Merge, bool) {
	if m, ok := t.Merge(); ok {
		return m, true
	}
	ended := pulled == stateMerged || pulled == stateClosed
	moved := main != "" && t.mainHead != "" && main != t.mainHead
	if !t.closed || !t.prOpen || (!moved && !ended) {
		return Merge{}, false
	}
	return Merge{id: MainID(len(t.merges) + 1), checkedTree: t.checkedTree}, true
}

func (t *Theme) merge(id string) *Merge {
	if n := len(t.merges); n > 0 && t.merges[n-1].id == id {
		return t.merges[n-1]
	}
	m := &Merge{id: id, checkedTree: t.checkedTree}
	t.merges = append(t.merges, m)
	return m
}

func (t *Theme) endMerge(e domain.Entry, rd Reading, tree string) {
	m := t.merge(e.Run().Target().Slice())
	step, d := e.Run().Step(), e.Decision()
	if step == domain.StepPublish && rd.Tree() != "" && rd.Tree() != m.checkedTree {
		m.version++
	}
	switch {
	case d == domain.GateBack && step == domain.StepPublish:
		m.fix = true
	case d != domain.GatePass:
	case step == domain.StepImplement:
		m.fix = false
		m.version++
	case step == domain.StepCheck:
		if tree == "" {
			tree = rd.Tree()
		}
		m.checked, m.checkedTree = m.version, tree
	case step == domain.StepPublish:
		m.closed = true
		t.notePR(rd)
	}
	if e.Closes() {
		m.closed = true
	}
}

// WHY: 読めない空の値で上書きすると、開いている PR を追わなくなる
func (t *Theme) notePR(rd Reading) {
	if rd.State() != "" {
		t.prOpen = rd.State() == stateDraft || rd.State() == stateOpen
	}
	if rd.MainHead() != "" {
		t.mainHead = rd.MainHead()
	}
}
