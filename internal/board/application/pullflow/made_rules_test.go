//declscope:core

package pullflow

import (
	"context"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

const madeHead = "0f0f0f"

// WHY: 状態の置き場の替え玉は口ごとに1つにするので、ここは付けるロックの約束だけを数える
type madeHold struct {
	refused pulls.VideoRefusal
	holds   int
	done    []bool
}

func (h *madeHold) made() VideoMade {
	return VideoMade{Dir: "/jobs/v1/copy", Head: madeHead, Hold: func() (func(bool), pulls.VideoRefusal) {
		if h.refused != pulls.VideoAccepted {
			return nil, h.refused
		}
		h.holds++
		return func(attached bool) { h.done = append(h.done, attached) }, pulls.VideoAccepted
	}}
}

func TestOnlyAVideoSeenOnThePullIsReportedAsAttached(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		f, hub, files := newVideoFlow("人の本文\n")
		end := rapid.SampledFrom([]string{"done", "failed", "unknown"}).Draw(r, "end")
		switch end {
		case "failed":
			hub.refuse = errNoReply
		case "unknown":
			hub.downAfterWrite = true
		}
		hold := &madeHold{}
		review, refused := f.ChooseMade("o/r", 1, "/jobs/v1/film/out/video.mp4", hold.made())
		if refused != pulls.VideoAccepted || hold.holds != 0 || files.into != "/jobs/v1/copy" {
			r.Fatal("選ぶだけでロックを持ったか、写しが動画のフォルダの外", refused, hold.holds, files.into)
		}
		work, refused := f.Attach(review.Pick, message.English)
		if refused != pulls.VideoAccepted || hold.holds != 1 || len(hold.done) != 0 {
			r.Fatal(refused, hold.holds, hold.done)
		}
		if _, again := f.Attach(review.Pick, message.English); again == pulls.VideoAccepted || hold.holds != 1 {
			r.Fatal("作業中の2つ目がロックを持った", again, hold.holds)
		}
		work(context.Background())
		if len(hold.done) != 1 || hold.done[0] != (end == "done") {
			r.Fatal(end, hold.done)
		}
	})
}

func TestNothingStartsWhileTheMadeVideoCannotBeHeld(t *testing.T) {
	f, hub, _ := newVideoFlow("人の本文\n")
	hold := &madeHold{refused: pulls.VideoBusy}
	review, refused := f.ChooseMade("o/r", 1, "/jobs/v1/film/out/video.mp4", hold.made())
	if refused != pulls.VideoAccepted {
		t.Fatal(refused)
	}
	if work, refused := f.Attach(review.Pick, message.English); work != nil || refused != pulls.VideoBusy || hub.uploads != 0 {
		t.Fatal(refused, hub.uploads)
	}
	if _, has := f.Job("o/r", 1); has {
		t.Fatal("仕事を受け付けた")
	}
}

func TestTheMarkKeepsTheHeadFromWhenTheVideoWasStarted(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		before := rapid.SampledFrom([]string{"人の本文\n", "# 見出し\r\n\r\n本文\r\n", "末尾に改行なし"}).Draw(r, "body")
		f, hub, _ := newVideoFlow(before)
		hold := &madeHold{}
		review, refused := f.ChooseMade("o/r", 1, "/jobs/v1/film/out/video.mp4", hold.made())
		if refused != pulls.VideoAccepted {
			r.Fatal(refused)
		}
		work, refused := f.Attach(review.Pick, message.English)
		if refused != pulls.VideoAccepted {
			r.Fatal(refused)
		}
		work(context.Background())
		if !strings.Contains(hub.body, "head="+madeHead+" ") || strings.Contains(hub.body, "head=abc ") || !strings.HasSuffix(hub.body, before) {
			r.Fatalf("%q", hub.body)
		}
	})
}
