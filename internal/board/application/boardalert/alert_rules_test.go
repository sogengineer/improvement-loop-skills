//declscope:core

package boardalert

import (
	"maps"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
)

const day = int64(24 * 60 * 60 * 1000)

func ask(lane, kind string, at int64) boardview.Turn {
	t := boardview.Turn{Lane: lane, Kind: kind, At: at}
	if kind == escalation {
		t.Escalation = &boardview.Escalation{Title: "周の止まった所"}
	} else {
		t.Question = &boardview.Question{Title: "周の問い"}
	}
	return t
}

func loopOf(key string, started int64, themes []boardview.Theme, round ...boardview.Turn) boardview.Loop {
	v := &boardview.View{StartedAt: &started, Themes: themes, RoundTurns: round, Turns: len(round)}
	for _, t := range themes {
		v.Turns += len(t.Turns)
	}
	return boardview.Loop{Key: key, Repo: boardview.Label{ID: "o/r", Name: "r"}, View: v}
}

func boardOf(loops ...boardview.Loop) boardview.Board {
	return boardview.Board{Now: 100 * day, Loops: loops}
}

func stop(l boardview.Loop, why string) boardview.Loop {
	v := *l.View
	v.Runner.CanResume, v.Runner.Why = true, &why
	v.Turns++
	l.View = &v
	return l
}

func keys(list []Notice) []string {
	out := make([]string, 0, len(list))
	for _, n := range list {
		out = append(out, n.Loop+"/"+n.Key)
	}
	return out
}

func drawLoop(r *rapid.T, key string) boardview.Loop {
	count := rapid.IntRange(0, 3).Draw(r, "themes")
	themes := make([]boardview.Theme, 0, count)
	for i := range make([]struct{}, count) {
		lane := "r1-" + strconv.Itoa(i)
		theme := boardview.Theme{Lane: lane, Title: "題", State: rapid.SampledFrom([]string{"running", "asking", awaiting}).Draw(r, "state")}
		if theme.State == "asking" {
			theme.Turns = []boardview.Turn{ask(lane, "question", rapid.Int64Range(1, 3).Draw(r, "at"))}
		}
		themes = append(themes, theme)
	}
	var round []boardview.Turn
	if rapid.Bool().Draw(r, "round") {
		round = append(round, ask("r1", escalation, rapid.Int64Range(1, 3).Draw(r, "roundAt")))
	}
	l := loopOf(key, rapid.Int64Range(1, 3).Draw(r, "started")*day, themes, round...)
	if rapid.Bool().Draw(r, "stopped") {
		l = stop(l, "理由")
	}
	return l
}

func drawBoard(r *rapid.T) boardview.Board {
	count := rapid.IntRange(0, 3).Draw(r, "loops")
	loops := make([]boardview.Loop, 0, count)
	for i := range make([]struct{}, count) {
		loops = append(loops, drawLoop(r, "loop"+strconv.Itoa(i)))
	}
	return boardOf(loops...)
}

func TestTheSameBoardTwiceSaysNothingTheSecondTime(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		before, b := drawBoard(r), drawBoard(r)
		seen, _ := Arrivals(Seen{}, before)
		seen, _ = Arrivals(seen, b)
		if _, again := Arrivals(seen, b); len(again) != 0 {
			r.Fatalf("2回目に知らせた: %q", keys(again))
		}
	})
}

func TestAFirstSeenLoopIsOnlyRemembered(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		b := drawBoard(r)
		seen, fresh := Arrivals(Seen{}, b)
		if len(fresh) != 0 || len(seen) != len(b.Loops) {
			r.Fatalf("初めてのループ: %q 覚え %v", keys(fresh), seen)
		}
	})
}

func TestUnreadOrMissingReadsTellEveryNewKeyExactlyOnce(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		full := drawBoard(r)
		empty := make([]boardview.Loop, 0, len(full.Loops))
		for _, l := range full.Loops {
			empty = append(empty, loopOf(l.Key, day, nil))
		}
		seen, _ := Arrivals(Seen{}, boardOf(empty...))
		reads := rapid.IntRange(1, 6).Draw(r, "reads")
		told := make([]string, 0, reads)
		for range make([]struct{}, reads) {
			var read []boardview.Loop
			for _, l := range full.Loops {
				switch rapid.SampledFrom([]string{"read", "unread", "missing"}).Draw(r, "how") {
				case "read":
					read = append(read, l)
				case "unread":
					l.View = nil
					read = append(read, l)
				}
			}
			var fresh []Notice
			seen, fresh = Arrivals(seen, boardOf(read...))
			for _, key := range keys(fresh) {
				if slices.Contains(told, key) {
					r.Fatalf("同じ鍵を2度出した: %s", key)
				}
				told = append(told, key)
			}
		}
		_, last := Arrivals(seen, full)
		told = append(told, keys(last)...)
		all := make([]Notice, 0, len(told))
		for _, l := range full.Loops {
			all = append(all, turnsOf([]boardview.Loop{l})...)
			all = append(all, readyOf(l)...)
		}
		want := keys(all)
		slices.Sort(want)
		slices.Sort(told)
		if !slices.Equal(told, want) {
			r.Fatalf("知らせた鍵 %q（%q を1度ずつのはず）", told, want)
		}
	})
}

func TestAStopThatWentAwayAndCameBackIsToldAgain(t *testing.T) {
	running := boardOf(loopOf("a", day, nil))
	stopped := boardOf(stop(loopOf("a", day, nil), "理由"))
	seen, _ := Arrivals(Seen{}, running)
	for i, b := range []boardview.Board{stopped, stopped, running, stopped} {
		var fresh []Notice
		seen, fresh = Arrivals(seen, b)
		if want := i == 0 || i == 3; (len(fresh) == 1) != want {
			t.Fatalf("%d 回目: %q", i, keys(fresh))
		}
	}
}

func TestArrivalsLeavesTheGivenMemoryAlone(t *testing.T) {
	seen := Seen{"a": {}, "gone": {"r1@1"}}
	before := maps.Clone(seen)
	next, fresh := Arrivals(seen, boardOf(stop(loopOf("a", day, nil), "理由")))
	if !reflect.DeepEqual(seen, before) || len(fresh) != 1 || !slices.Equal(next["gone"], []string{"r1@1"}) {
		t.Fatalf("渡した覚え %v 新しい覚え %v %q", seen, next, keys(fresh))
	}
}

func TestTurnsAreOrderedLikeTheScreen(t *testing.T) {
	theme := func(lane, sub, kind string, at int64) boardview.Theme {
		return boardview.Theme{Lane: lane, Title: lane + " の題", State: "asking", Turns: []boardview.Turn{ask(sub, kind, at)}}
	}
	older := stop(loopOf("older", 98*day, []boardview.Theme{theme("r1-1", "r1-1/impl", "question", 1), theme("r1-2", "r1-2", escalation, 9)},
		ask("r1", "question", 5)), "落ちた")
	name := "新しいループ"
	newer := loopOf("newer", 99*day, []boardview.Theme{theme("r1-1", "r1-1", "question", 1)}, ask("r2", escalation, 7))
	newer.Name = &name
	b := boardOf(older, newer)
	got := Turns(b)
	want := []Notice{
		{Kind: KindStopped, Key: "stopped", Loop: "older", Title: "落ちた", LoopName: "r"},
		{Kind: KindTurn, Key: "r2@7", Loop: "newer", Lane: "round", Title: "周の止まった所", LoopName: name},
		{Kind: KindTurn, Key: "r1@5", Loop: "older", Lane: "round", Title: "周の問い", LoopName: "r"},
		{Kind: KindTurn, Key: "r1-2@9", Loop: "older", Lane: "r1-2", Title: "r1-2 の題", LoopName: "r"},
		{Kind: KindTurn, Key: "r1-1@1", Loop: "newer", Lane: "r1-1", Title: "r1-1 の題", LoopName: name},
		{Kind: KindTurn, Key: "r1-1/impl@1", Loop: "older", Lane: "r1-1", Title: "r1-1 の題", LoopName: "r"},
	}
	if !slices.Equal(got, want) || Count(b) != len(want) {
		t.Fatalf("並び %+v 数 %d", got, Count(b))
	}
}

func TestReadyListsThemesWaitingForTheMerge(t *testing.T) {
	b := boardOf(loopOf("a", day, []boardview.Theme{{Lane: "r1-1", Title: "出た", State: awaiting}, {Lane: "r1-2", State: "merged"}}))
	want := []Notice{{Kind: KindReady, Key: "ready:r1-1", Loop: "a", Lane: "r1-1", Title: "出た", LoopName: "r"}}
	if got := Ready(b); !slices.Equal(got, want) {
		t.Fatalf("マージ待ち %+v", got)
	}
}

func TestAPastLoopIsNotCountedButStillArrives(t *testing.T) {
	old := stop(loopOf("old", day, nil), "理由")
	newer := loopOf("new", 99*day, nil)
	b := boardOf(old, newer)
	if Count(b) != 0 || len(Turns(b)) != 0 {
		t.Fatalf("前のループを数えた: %d %q", Count(b), keys(Turns(b)))
	}
	if _, fresh := Arrivals(Seen{"old": {}}, b); len(fresh) != 1 {
		t.Fatalf("前のループの知らせ: %q", keys(fresh))
	}
	for name, change := range map[string]func(*boardview.Loop, *boardview.Board){
		"別のリポジトリ":  func(l *boardview.Loop, _ *boardview.Board) { l.Repo.ID = "o/other" },
		"3日たっていない": func(_ *boardview.Loop, b *boardview.Board) { b.Now = day + quietMillis - 1 },
		"始まっていない":  func(l *boardview.Loop, _ *boardview.Board) { l.View.StartedAt = nil },
	} {
		kept, board := stop(loopOf("old", day, nil), "理由"), boardOf()
		change(&kept, &board)
		board.Loops = []boardview.Loop{kept, newer}
		if Count(board) != 1 {
			t.Errorf("%s: 数えない", name)
		}
	}
}
