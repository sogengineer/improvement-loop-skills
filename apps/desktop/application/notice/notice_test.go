//declscope:core

package notice_test

import (
	"slices"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/apps/desktop/application/notice"
	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardalert"
)

func turn(key string) boardalert.Notice {
	return boardalert.Notice{Kind: boardalert.KindTurn, Key: key, Loop: "k", Lane: "r1-1", Title: "要求", LoopName: "名"}
}

func TestOfNothing(t *testing.T) {
	if got := notice.Of(nil, false); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestOfShowsUpToThreeOneByOne(t *testing.T) {
	stopped := boardalert.Notice{Kind: boardalert.KindStopped, Key: "stopped", Loop: "k", LoopName: "名"}
	ready := boardalert.Notice{Kind: boardalert.KindReady, Key: "ready:r1-1", Loop: "k", Lane: "r1-1", Title: "要求", LoopName: "名"}
	got := notice.Of([]boardalert.Notice{turn("r1-1@5"), stopped, ready}, false)
	want := []notice.Alert{
		{ID: "loop-board:k:r1-1@5", Title: "あなたの対応待ち", Subtitle: "名", Body: "要求", Hash: "#loop=k&item=r1-1"},
		{ID: "loop-board:k:stopped", Title: "ループが止まりました", Subtitle: "名", Body: "ランナーが停止しています", Hash: "#loop=k"},
		{ID: "loop-board:k:ready:r1-1", Title: "PR ができました", Subtitle: "名", Body: "要求", Hash: "#loop=k&item=r1-1&view=done"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%+v", got)
	}
}

func TestOfGathersFourOrMoreByKind(t *testing.T) {
	ready := boardalert.Notice{Kind: boardalert.KindReady, Key: "ready:a", Loop: "k"}
	got := notice.Of([]boardalert.Notice{ready, turn("a"), turn("b"), turn("c")}, false)
	want := []notice.Alert{{ID: "loop-board:summary:k:ready:a", Title: "Loop Board", Body: "あなたの対応待ち 3件・PR ができました 1件"}}
	if !slices.Equal(got, want) {
		t.Fatalf("%+v", got)
	}
}

func TestOfKeepsQuietWhileTheWindowIsInUse(t *testing.T) {
	if got := notice.Of([]boardalert.Notice{turn("a")}, true); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}
