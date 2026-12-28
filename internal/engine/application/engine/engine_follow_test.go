//declscope:core

package engine

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type fakeHub struct {
	head     string
	fetches  int
	pulls    int
	fetchErr error
	states   map[string]string
}

func (h *fakeHub) fetch(context.Context) error {
	h.fetches++
	return h.fetchErr
}

func (h *fakeHub) Fetch(ctx context.Context) error { return h.fetch(ctx) }
func (h *fakeHub) Ref(context.Context) string      { return "origin/main" }
func (h *fakeHub) Head() (string, error)           { return h.head, nil }

var _ MainlinePort = (*fakeHub)(nil)

func (h *fakeHub) pull(_ context.Context, branch string) (string, error) {
	h.pulls++
	return h.states[branch], nil
}

func followedRound(t *testing.T, e *Engine, f *fakeFiles) []domain.Entry {
	t.Helper()
	entries := []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "d", 1)}
	for i := 0; i < 20; i++ {
		tickets := mustTickets(t, e, entries)
		if len(tickets) == 0 {
			break
		}
		entries = runTicket(t, e, f, entries, tickets[0], happy)
	}
	return entries
}

func TestFollowAfterTheLastRoundEndsWhenThePullIsMerged(t *testing.T) {
	f := newFakeFiles()
	hub := &fakeHub{states: map[string]string{}}
	e := testEngine(f).WithMain((&movingHead{head: "M1"}).read).WithFollow(FollowOptions{Fetch: hub.fetch, Pull: hub.pull})
	entries := followedRound(t, e, f)
	if rec, _ := domain.FoldRecord(entries); rec.Lane("r1").State() != domain.Closed {
		t.Fatalf("周が閉じていない: %s", rec.Lane("r1").State())
	}
	now := entries[len(entries)-1].At()
	if got := e.Follow(context.Background(), entries, now); got.Over || hub.pulls != 1 || hub.fetches != 1 {
		t.Fatalf("開いた PR を追っていない: over=%v pulls=%d fetches=%d", got.Over, hub.pulls, hub.fetches)
	}
	if len(mustTickets(t, e, entries)) != 0 {
		t.Fatal("PR が開いたままで main も動かないのに券を出した")
	}
	hub.states[wrap.ThemeBranch(shape.Order{Round: 1, Theme: "t"})] = "merged"
	e.Follow(context.Background(), entries, now.Add(domain.Minute))
	if hub.pulls != 1 || hub.fetches != 1 {
		t.Fatalf("聞く間の内で聞き直した: pulls=%d fetches=%d", hub.pulls, hub.fetches)
	}
	e.Follow(context.Background(), entries, now.Add(DefaultPullEvery))
	tickets := mustTickets(t, e, entries)
	if len(tickets) != 1 || tickets[0].Lane != "r1/t/main-1" || tickets[0].Run.Step() != domain.StepPublish {
		t.Fatalf("マージ済みと聞けた PR の状態を記録させる券が無い: %+v", tickets)
	}
	entries = runTicket(t, e, f, entries, tickets[0], func(o shape.Order) shape.Outcome {
		r := happy(o)
		r.Result.Publish.State = "merged"
		return r
	})
	if got := e.Follow(context.Background(), entries, now.Add(2*DefaultPullEvery)); !got.Over || len(got.Entries) != 0 {
		t.Fatalf("PR が全部マージされたのに追いが終わらない: %+v", got)
	}
}

func TestFollowStopsAfterSevenDaysWithOneEscalation(t *testing.T) {
	f := newFakeFiles()
	hub := &fakeHub{states: map[string]string{}}
	e := testEngine(f).WithMain((&movingHead{head: "M1"}).read).WithFollow(FollowOptions{Fetch: hub.fetch, Pull: hub.pull})
	entries := followedRound(t, e, f)
	late := entries[len(entries)-1].At().Add(FollowWindow)
	hub.states[wrap.ThemeBranch(shape.Order{Round: 1, Theme: "t"})] = "merged"
	e.Follow(context.Background(), entries, late-1)
	if tickets, err := e.Tickets(entries, late-1); err != nil || len(tickets) != 1 {
		t.Fatalf("7日の前に、マージ済みと聞けた PR の券が無い: %+v %v", tickets, err)
	}
	got := e.Follow(context.Background(), entries, late)
	if !got.Over || len(got.Entries) != 1 || got.Entries[0].Note() != FollowEndNote || got.Entries[0].Cause() != domain.RunTimeLimit || got.Entries[0].Lane() != "" {
		t.Fatalf("7日で追うのをやめた1枚が無い: %+v", got)
	}
	entries = append(entries, got.Entries...)
	if again := e.Follow(context.Background(), entries, late.Add(domain.Hour)); !again.Over || len(again.Entries) != 0 {
		t.Fatalf("1枚を2回出した: %+v", again)
	}
	if tickets, err := e.Tickets(entries[:len(entries)-1], late); err != nil || len(tickets) != 0 {
		t.Fatalf("7日を過ぎて券を出した: %+v %v", tickets, err)
	}
	if got := e.Follow(context.Background(), entries[:len(entries)-1], late-1); got.Over {
		t.Fatal("7日の前に追うのをやめた")
	}
}

func TestFetchFailureIsNotedOnTheNextRunEnd(t *testing.T) {
	f := newFakeFiles()
	hub := &fakeHub{fetchErr: errors.New("つながらない"), states: map[string]string{}}
	e := testEngine(f).WithFollow(FollowOptions{Fetch: hub.fetch, Pull: hub.pull})
	entries := []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "d", 1)}
	if got := e.Follow(context.Background(), entries, 1); len(got.Notes) != 1 || got.Over {
		t.Fatalf("取れなかったことを返していない: %+v", got)
	}
	entries = runTicket(t, e, f, entries, mustTickets(t, e, entries)[0], happy)
	if note := entries[len(entries)-1].Note(); !strings.Contains(note, "main を GitHub から取れなかった") {
		t.Fatalf("記録の note に残っていない: %q", note)
	}
	entries = runTicket(t, e, f, entries, mustTickets(t, e, entries)[0], happy)
	if note := entries[len(entries)-1].Note(); strings.Contains(note, "GitHub") {
		t.Fatalf("同じ文を2回残した: %q", note)
	}
}
