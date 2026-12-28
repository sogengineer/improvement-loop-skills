//declscope:core

package menubar_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/apps/desktop/application/menubar"
	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
)

func board(turns, ready int, stopped bool) boardview.Board {
	v := &boardview.View{}
	for i := range turns {
		v.Themes = append(v.Themes, boardview.Theme{Lane: fmt.Sprintf("r1-%d", i), Title: fmt.Sprintf("要求%02d", i),
			Turns: []boardview.Turn{{Lane: fmt.Sprintf("r1-%d", i), At: int64(i)}}})
	}
	for i := range ready {
		v.Themes = append(v.Themes, boardview.Theme{Lane: fmt.Sprintf("m%d", i), State: "awaiting_merge"})
	}
	v.Turns = turns
	if stopped {
		v.Runner.CanResume = true
		v.Turns++
	}
	return boardview.Board{Loops: []boardview.Loop{{Key: "k", View: v}}}
}

func labels(s menubar.State) []string {
	out := make([]string, 0, len(s.Entries))
	for _, e := range s.Entries {
		out = append(out, e.Label)
	}
	return out
}

func TestOfWithNothingWaiting(t *testing.T) {
	got := menubar.Of(boardview.Board{})
	want := []string{"対応待ちはありません", "", "Loop Board を開く", "終了"}
	if got.Badge != "" || !slices.Equal(labels(got), want) || got.Entries[0].Action != menubar.ActionNone {
		t.Fatalf("%q %q", got.Badge, labels(got))
	}
}

func TestOfListsTheTurnsInOrderAndLinksThem(t *testing.T) {
	got := menubar.Of(board(2, 3, false))
	want := []string{"あなたの対応待ち 2件", "要求00", "要求01", "", "マージ待ち 3件", "", "Loop Board を開く", "終了"}
	if got.Badge != "2" || !slices.Equal(labels(got), want) {
		t.Fatalf("%q %q", got.Badge, labels(got))
	}
	if e := got.Entries[1]; e.Action != menubar.ActionOpen || e.Hash != "#loop=k&item=r1-0" {
		t.Fatalf("%+v", e)
	}
	if e := got.Entries[4]; e.Action != menubar.ActionOpen || e.Hash != "#view=done" {
		t.Fatalf("%+v", e)
	}
}

func TestOfShowsTenTurnsThenTheRest(t *testing.T) {
	ten := labels(menubar.Of(board(10, 0, false)))
	if ten[10] != "要求09" || ten[11] != "" {
		t.Fatalf("10件は全部並ぶ: %q", ten)
	}
	eleven := menubar.Of(board(11, 0, false))
	if eleven.Badge != "11" || labels(eleven)[10] != "要求09" || eleven.Entries[11].Label != "ほか 1件" || eleven.Entries[11].Action != menubar.ActionShow {
		t.Fatalf("%q", labels(eleven))
	}
}

func TestOfNamesAStopWithoutAReason(t *testing.T) {
	got := menubar.Of(board(0, 0, true))
	if got.Badge != "1" || got.Entries[1].Label != "ランナーが停止しています" || got.Entries[1].Hash != "#loop=k" {
		t.Fatalf("%q %+v", got.Badge, got.Entries)
	}
}

func TestUnreadShowsOnlyOpenAndQuit(t *testing.T) {
	if got := menubar.Unread(); got.Badge != "" || !slices.Equal(labels(got), []string{"Loop Board を開く", "終了"}) {
		t.Fatalf("%q", labels(got))
	}
}
