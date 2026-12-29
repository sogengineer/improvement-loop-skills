//declscope:core

package engine

import (
	"context"
	"slices"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const FollowWindow = 7 * 24 * domain.Hour

// WHY: 追うのをやめた行はこの文で見分ける。文を変えると、記録済みのループで同じ行をもう1回出す
const FollowEndNote = "最後の周が閉じてから7日たっても、ループが出した PR が開いたままなので、main の取り込みのために追うのをやめ、ランナーを終えた。開いている PR は、人がマージするか閉じる"

const (
	DefaultFetchEvery = 5 * domain.Minute
	DefaultPullEvery  = 15 * domain.Minute
)

type FollowOptions struct {
	Fetch      func(ctx context.Context) error
	Pull       func(ctx context.Context, branch string) (string, error)
	FetchEvery domain.Span
	PullEvery  domain.Span
}

type Follow struct {
	Over    bool
	Entries []domain.Entry
	Notes   []string
}

func (e *Engine) WithFollow(o FollowOptions) *Engine {
	if o.FetchEvery <= 0 {
		o.FetchEvery = DefaultFetchEvery
	}
	if o.PullEvery <= 0 {
		o.PullEvery = DefaultPullEvery
	}
	e.follow = o
	return e
}

func (e *Engine) Follow(ctx context.Context, entries []domain.Entry, now domain.Instant) Follow {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out Follow
	if f := e.follow.Fetch; f != nil && (e.fetchedAt == 0 || now >= e.fetchedAt.Add(e.follow.FetchEvery)) {
		e.fetchedAt = now
		if err := f(ctx); err != nil {
			e.fetchNote = message.New("main を GitHub から取れなかった（前の先頭のまま続けた）: %s", "Could not fetch main from GitHub (went on with the previous head): %s", err).In(e.opts.Language)
			out.Notes = append(out.Notes, e.fetchNote)
		}
	}
	p := progress.FoldWith(entries, Readings)
	following := p.Following()
	if followExpired(p, entries, now) {
		out.Over = true
		if !followEnded(entries) {
			out.Entries = []domain.Entry{domain.NewEscalatedEntry(domain.NewStamp(now, 0, "", 0), domain.RunTimeLimit, "", 0).WithNote(FollowEndNote)}
		}
		return out
	}
	out.Over = p.Settled() && len(following) == 0
	if pull := e.follow.Pull; pull != nil && len(following) > 0 && (e.pulledAt == 0 || now >= e.pulledAt.Add(e.follow.PullEvery)) {
		e.pulledAt = now
		for _, t := range following {
			state, err := pull(ctx, wrap.ThemeBranch(shape.Order{Round: t.Round(), Theme: t.Name(), Branch: t.Branch()}))
			if err != nil {
				out.Notes = append(out.Notes, message.New("PR の状態を聞けなかった（%s）: %s", "Could not ask the state of the PR (%s): %s", t.Lane(), err).In(e.opts.Language))
				continue
			}
			e.pulled[t.Lane()] = state
		}
	}
	return out
}

func followExpired(p progress.Progress, entries []domain.Entry, now domain.Instant) bool {
	if !p.Settled() {
		return false
	}
	last := progress.RoundLane(p.Rounds())
	for i := len(entries) - 1; i >= 0; i-- {
		if entries[i].Lane() == last {
			return now >= entries[i].At().Add(FollowWindow)
		}
	}
	return false
}

// WHY: 画面と再開が別々に決めると、終わったループを再開できると見せる
func Finished(entries []domain.Entry) bool {
	p := progress.FoldWith(entries, Readings)
	return followEnded(entries) || p.Settled() && len(p.Following()) == 0
}

func followEnded(entries []domain.Entry) bool {
	return slices.ContainsFunc(entries, func(e domain.Entry) bool { return e.Kind() == domain.EscalatedKind && e.Note() == FollowEndNote })
}

// WHY: main を取れなかった文を、次の「実行の終わり」の note に1回だけ足す（記録に残す。エンジンは記録に書かないので、書く行に載せる）
func (e *Engine) withFetchNote(end domain.Entry) domain.Entry {
	if e.fetchNote == "" {
		return end
	}
	note := strings.TrimSpace(strings.Join([]string{end.Note(), e.fetchNote}, "\n"))
	e.fetchNote = ""
	return end.WithNote(note)
}
