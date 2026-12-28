//declscope:core

package pulls

import "github.com/sogengineer/improvement-loop-skills/internal/record/domain"

type Kind string

const (
	KindApprove  Kind = "approve"
	KindWithdraw Kind = "withdraw"
)

type Mark struct {
	at     domain.Instant
	repo   string
	number int
	kind   Kind
	base   string
	head   string
	patch  string
}

func NewMark(at domain.Instant, repo string, number int, kind Kind, head, patch string) Mark {
	return Mark{at: at, repo: repo, number: number, kind: kind, head: head, patch: patch}
}

func (m Mark) Into(base string) Mark {
	m.base = base
	return m
}

func (m Mark) At() domain.Instant { return m.at }

func (m Mark) Repo() string { return m.repo }

func (m Mark) Number() int { return m.number }

func (m Mark) Kind() Kind { return m.kind }

func (m Mark) Base() string { return m.base }

func (m Mark) Head() string { return m.head }

func (m Mark) Patch() string { return m.patch }

type Approval struct {
	mark Mark
}

func (a Approval) At() domain.Instant { return a.mark.At() }

// WHY: 時刻でなく記録の並びで決める。時計が戻ると、取り消した Approve が生き返る
func Approved(marks []Mark, repo string, number int) (Approval, bool) {
	var last Approval
	found := false
	for _, m := range marks {
		if m.Repo() != repo || m.Number() != number {
			continue
		}
		switch m.Kind() {
		case KindApprove:
			last, found = Approval{mark: m}, true
		case KindWithdraw:
			last, found = Approval{}, false
		}
	}
	return last, found
}

// WHY: 取り込む先が替わると、先頭が同じでも入る中身が変わるので、指紋が同じときだけ効かせる
func (a Approval) For(base string) Approval {
	if base == "" || a.mark.Base() != base {
		a.mark.head = ""
	}
	return a
}

// WHY: 空の指紋どうしを同じと数えると、指紋を取れなかった別の中身に Approve が効く
func (a Approval) Covers(head string, patch func() string) bool {
	if head == "" {
		return false
	}
	if a.mark.Head() == head {
		return true
	}
	return a.mark.Patch() != "" && patch() == a.mark.Patch()
}
