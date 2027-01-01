//declscope:core

package pullflow

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const assetURL = "https://github.com/user-attachments/assets/"

var errNoReply = errors.New("返事が無い")

// WHY: 本物と同じく本文を書くたびに履歴へ行を足す。足さないと別の直しを数えられない
type fakeVideoHub struct {
	body               string
	state              string
	private, old, down bool
	noHistory, silent  bool
	edits              []pulls.VideoEdit
	downAfterWrite     bool
	uploads, writes    int
	// WHY: 書き込みの前と後に、ほかの人の直しや失敗を差し込む
	beforeWrite, afterWrite func()
	refuse                  error
	lose                    error
	keepImage               bool
}

func (h *fakeVideoHub) edit(body string) { h.record(body, false) }

func (h *fakeVideoHub) record(body string, mine bool) {
	h.body = body
	h.edits = append(h.edits, pulls.NewVideoEdit(fmt.Sprint("e", len(h.edits)), mine))
}

func (h *fakeVideoHub) Fresh(string, int) (boardview.Pull, bool) { return boardview.Pull{}, true }

func (h *fakeVideoHub) PullBody(string, int) (pulls.VideoBody, bool) {
	if h.down {
		return pulls.VideoBody{}, false
	}
	state := pulls.State(h.state)
	if state == "" {
		state = pulls.StateMerged
	}
	history := append([]pulls.VideoEdit{}, h.edits...)
	if h.noHistory {
		history = nil
	}
	return pulls.NewVideoBody(h.body, "abc", state, h.private, history), true
}

func (h *fakeVideoHub) CanAttach() bool { return !h.old }

func (h *fakeVideoHub) Attach(_ string, _ int, body, file string) error {
	h.uploads++
	url := assetURL + fmt.Sprint("v", h.uploads)
	if !h.keepImage {
		body = strings.Replace(body, "![]("+file[strings.LastIndex(file, "/")+1:]+")", url, 1)
	}
	return h.send(body)
}

func (h *fakeVideoHub) WriteBody(_ string, _ int, body string) error { return h.send(body) }

func (h *fakeVideoHub) send(body string) error {
	h.writes++
	if h.beforeWrite != nil {
		h.beforeWrite()
	}
	if h.refuse != nil {
		return h.refuse
	}
	if h.silent {
		h.body = body
	} else {
		h.record(body, true)
	}
	if h.afterWrite != nil {
		h.afterWrite()
	}
	h.down = h.down || h.downAfterWrite
	return h.lose
}

type fakeVideoFiles struct {
	size    int64
	start   string
	broken  bool
	dropped []string
	copies  int
	into    string
	// WHY: 元のファイルと写しで違う中身を返し、確かめた後の差し替えを起こす
	grown, cut bool
}

func (s *fakeVideoFiles) Whole(string) bool { return !s.cut }

func (s *fakeVideoFiles) Inspect(path string) (int64, []byte, error) {
	if s.broken {
		return 0, nil, errNoReply
	}
	if s.grown && strings.HasPrefix(path, "/tmp/c") {
		return pulls.VideoSizeLimit + 1, []byte(s.start), nil
	}
	return s.size, []byte(s.start), nil
}

func (s *fakeVideoFiles) Copy(_, dir string) (string, error) {
	s.copies++
	s.into = dir
	return fmt.Sprintf("/tmp/c%d/video-%d.mp4", s.copies, s.copies), nil
}

func (s *fakeVideoFiles) Drop(file string) { s.dropped = append(s.dropped, file) }

func newVideoFlow(body string) (*VideoFlow, *fakeVideoHub, *fakeVideoFiles) {
	hub := &fakeVideoHub{body: body}
	files := &fakeVideoFiles{size: 100, start: "\x00\x00\x00\x18ftypisom"}
	return &VideoFlow{GitHub: hub, Files: files, Wait: func(context.Context, domain.Span) error { return nil }}, hub, files
}

// WHY: 仕事をその場で回すと、待ちを置かずに結果を読める
func perform(t *testing.T, f *VideoFlow, number int, work func(context.Context), refused pulls.VideoRefusal) VideoJob {
	t.Helper()
	if refused != pulls.VideoAccepted {
		t.Fatal(refused)
	}
	work(context.Background())
	job, _ := f.Job("o/r", number)
	return job
}

// WHY: 今の本文を見て確かめの窓を開き、そのまま押す
func remove(t *testing.T, f *VideoFlow) VideoJob {
	t.Helper()
	hub, _ := f.GitHub.(*fakeVideoHub)
	return removeSeen(t, f, VideoSeen(hub.body))
}

func removeSeen(t *testing.T, f *VideoFlow, seen string) VideoJob {
	t.Helper()
	work, refused := f.Remove("o/r", 1, seen)
	return perform(t, f, 1, work, refused)
}

func choose(t *testing.T, f *VideoFlow) string {
	t.Helper()
	review, refused := f.Choose("o/r", 1, "/home/me/demo.mp4")
	if refused != pulls.VideoAccepted || review.Name != "demo.mp4" {
		t.Fatalf("%q %+v", refused, review)
	}
	return review.Pick
}

func attachOnce(t *testing.T, f *VideoFlow, pick string) VideoJob {
	t.Helper()
	work, refused := f.Attach(pick, message.English)
	return perform(t, f, 1, work, refused)
}

func TestAttachingPutsTheVideoOnTopAndDropsTheCopy(t *testing.T) {
	f, hub, files := newVideoFlow("人の本文\n")
	job := attachOnce(t, f, choose(t, f))
	if job.Result != pulls.VideoDone || job.Others != pulls.VideoAlone || job.Working {
		t.Fatalf("%+v", job)
	}
	if !strings.Contains(hub.body, "## Explainer video\n\n"+assetURL+"v1\n") || !strings.HasSuffix(hub.body, "\n人の本文\n") {
		t.Fatalf("%q", hub.body)
	}
	if len(files.dropped) != 1 {
		t.Fatal("写しが残った", files.dropped)
	}
	if job = attachOnce(t, f, choose(t, f)); job.Result != pulls.VideoDone || strings.Count(hub.body, assetURL) != 1 {
		t.Fatalf("差し替え: %+v %q", job, hub.body)
	}
}

func TestNothingIsWrittenWhenRefused(t *testing.T) {
	for name, one := range map[string]struct {
		set  func(*fakeVideoHub, *fakeVideoFiles)
		want pulls.VideoRefusal
	}{
		"壊れた目印":   {func(h *fakeVideoHub, _ *fakeVideoFiles) { h.body = "<!-- loop-board:video:end -->" }, pulls.VideoMarksBad},
		"閉じた PR":  {func(h *fakeVideoHub, _ *fakeVideoFiles) { h.state = string(pulls.StateClosed) }, pulls.VideoClosed},
		"古い gh":   {func(h *fakeVideoHub, _ *fakeVideoFiles) { h.old = true }, pulls.VideoOldGH},
		"本文が読めない": {func(h *fakeVideoHub, _ *fakeVideoFiles) { h.down = true }, pulls.VideoUnreadable},
		"空":       {func(_ *fakeVideoHub, s *fakeVideoFiles) { s.size = 0 }, pulls.VideoEmpty},
		"大きすぎる":   {func(_ *fakeVideoHub, s *fakeVideoFiles) { s.size = pulls.VideoSizeLimit + 1 }, pulls.VideoTooLarge},
		"MP4 でない": {func(_ *fakeVideoHub, s *fakeVideoFiles) { s.start = "GIF89a------" }, pulls.VideoNotMP4},
		"開けない":    {func(_ *fakeVideoHub, s *fakeVideoFiles) { s.broken = true }, pulls.VideoUnreadable},
	} {
		f, hub, files := newVideoFlow("x")
		one.set(hub, files)
		if _, refused := f.Choose("o/r", 1, "/a.mp4"); refused != one.want || hub.writes != 0 {
			t.Errorf("%s: %q %d", name, refused, hub.writes)
		}
	}
}

func TestARefusalFoundJustBeforeUploadingWritesNothing(t *testing.T) {
	f, hub, _ := newVideoFlow("x")
	pick := choose(t, f)
	hub.body = "<!-- loop-board:video:end -->"
	if job := attachOnce(t, f, pick); job.Refused != pulls.VideoMarksBad || job.Result != pulls.VideoUnchanged || hub.writes != 0 {
		t.Fatalf("%+v", job)
	}
	hub.down = true
	if job := attachOnce(t, f, pick); job.Refused != pulls.VideoUnreadable || hub.writes != 0 {
		t.Fatalf("%+v", job)
	}
}

func TestTheResultAlwaysMatchesTheBodyOnGitHub(t *testing.T) {
	for name, one := range map[string]struct {
		set  func(*fakeVideoHub)
		want pulls.VideoResult
		said string
	}{
		"上げる前に切れた":    {func(h *fakeVideoHub) { h.refuse = errNoReply }, pulls.VideoUnchanged, errNoReply.Error()},
		"上げた後に書けなかった": {func(h *fakeVideoHub) { h.keepImage, h.lose = true, errNoReply }, pulls.VideoHalfway, errNoReply.Error()},
		"書けたが返事が無い":   {func(h *fakeVideoHub) { h.lose = context.DeadlineExceeded }, pulls.VideoDone, ""},
		"読み直せない":      {func(h *fakeVideoHub) { h.downAfterWrite, h.lose = true, errNoReply }, pulls.VideoUnknown, ""},
	} {
		f, hub, _ := newVideoFlow("x")
		pick := choose(t, f)
		one.set(hub)
		if job := attachOnce(t, f, pick); job.Result != one.want || job.Said != one.said {
			t.Errorf("%s: %+v %q", name, job, hub.body)
		}
	}
}

func TestTryingAgainAfterNoReplyNeverUploadsTwice(t *testing.T) {
	f, hub, _ := newVideoFlow("x")
	pick := choose(t, f)
	hub.downAfterWrite, hub.lose = true, context.DeadlineExceeded
	if job := attachOnce(t, f, pick); job.Result != pulls.VideoUnknown {
		t.Fatalf("%+v", job)
	}
	if job := attachOnce(t, f, pick); job.Result != pulls.VideoUnknown || hub.uploads != 1 {
		t.Fatalf("読めない間の押し直し: %+v %d", job, hub.uploads)
	}
	hub.down, hub.downAfterWrite = false, false
	if job := attachOnce(t, f, pick); job.Result != pulls.VideoDone || job.Others != pulls.VideoAlone || hub.uploads != 1 {
		t.Fatalf("%+v %d", job, hub.uploads)
	}
}

func TestRemovingGivesBackTheBodyAndUploadsNothing(t *testing.T) {
	const human = "本文\r\n\r\n```\r\ncode  \r\n```"
	f, hub, _ := newVideoFlow(human)
	attachOnce(t, f, choose(t, f))
	hub.old = true
	if job := remove(t, f); job.Result != pulls.VideoDone || job.Others != pulls.VideoAlone || hub.body != human || hub.uploads != 1 {
		t.Fatalf("%+v %q %d", job, hub.body, hub.uploads)
	}
	if job := remove(t, f); job.Result != pulls.VideoDone || hub.writes != 2 {
		t.Fatalf("消えた物をもう一度: %+v %d", job, hub.writes)
	}
}

func TestRemovingAgainAfterNoReplyStillReportsOtherEdits(t *testing.T) {
	f, hub, _ := newVideoFlow("本文")
	attachOnce(t, f, choose(t, f))
	hub.beforeWrite = func() { hub.edit(hub.body + "\n足した") }
	hub.downAfterWrite = true
	seen := VideoSeen(hub.body)
	if job := removeSeen(t, f, seen); job.Result != pulls.VideoUnknown {
		t.Fatalf("%+v", job)
	}
	if job := removeSeen(t, f, seen); job.Result != pulls.VideoUnchanged || job.Refused != pulls.VideoUnreadable {
		t.Fatalf("%+v", job)
	}
	hub.down = false
	if job := removeSeen(t, f, seen); job.Result != pulls.VideoDone || job.Others != pulls.VideoEdited || hub.writes != 2 {
		t.Fatalf("%+v %d", job, hub.writes)
	}
}

func TestRemovingIsRefusedOrLeftAsIs(t *testing.T) {
	f, hub, _ := newVideoFlow("本文")
	attachOnce(t, f, choose(t, f))
	hub.state = string(pulls.StateClosed)
	if job := remove(t, f); job.Refused != pulls.VideoClosed || hub.writes != 1 {
		t.Fatalf("%+v", job)
	}
	hub.state, hub.refuse = "", errNoReply
	if job := remove(t, f); job.Result != pulls.VideoUnchanged || job.Said == "" || job.Others != pulls.VideoAlone {
		t.Fatalf("%+v", job)
	}
}

func TestOnlyOneWorkRunsForAPullAtATime(t *testing.T) {
	f, _, files := newVideoFlow("x")
	pick := choose(t, f)
	work, _ := f.Attach(pick, message.Japanese)
	_, again := f.Attach(pick, message.Japanese)
	_, removed := f.Remove("o/r", 1, "")
	_, chosen := f.Choose("o/r", 1, "/b.mp4")
	if again != pulls.VideoBusy || removed != pulls.VideoBusy || chosen != pulls.VideoBusy {
		t.Fatal("2つ目が通った", again, removed, chosen)
	}
	if _, other := f.Remove("o/r", 2, ""); other != pulls.VideoAccepted {
		t.Fatal("違う PR まで止めた")
	}
	f.Cancel(pick)
	if _, has := f.Copied(pick); !has || len(files.dropped) != 1 {
		t.Fatal("作業中の写しを消した", files.dropped)
	}
	work(context.Background())
}

func TestChoosingAgainAndCancelingDropTheCopy(t *testing.T) {
	f, hub, files := newVideoFlow("x")
	first := choose(t, f)
	second := choose(t, f)
	if _, has := f.Copied(first); has {
		t.Fatal("前の選びが残った")
	}
	if _, refused := f.Attach(first, message.Japanese); refused != pulls.VideoNoPick {
		t.Fatal(refused)
	}
	f.Cancel(second)
	if _, has := f.Copied(second); has || len(files.dropped) != 2 || hub.writes != 0 {
		t.Fatal(files.dropped)
	}
	hub.private = true
	if review, _ := f.Choose("o/r", 1, "/a.mp4"); review.Public {
		t.Fatal("非公開が公開になった")
	}
}

func TestAVideoReviewedAsPrivateIsNotUploadedOnceEveryoneCanSee(t *testing.T) {
	f, hub, _ := newVideoFlow("x")
	hub.private = true
	pick := choose(t, f)
	hub.private = false
	if job := attachOnce(t, f, pick); job.Refused != "nowPublic" || hub.uploads != 0 {
		t.Fatalf("%+v %d", job, hub.uploads)
	}
}

func TestTheCopyToUploadIsCheckedAgain(t *testing.T) {
	f, hub, files := newVideoFlow("x")
	hub.private, files.grown = true, true
	if _, refused := f.Choose("o/r", 1, "/a.mp4"); refused != pulls.VideoTooLarge || len(files.dropped) != 1 {
		t.Fatal(refused, files.dropped)
	}
}

func otherVideo(head string) string {
	return "<!-- loop-board:video:start head=" + head + " -->\n## Explainer video\n\n" + assetURL + "other\n\n<!-- loop-board:video:end -->\nx"
}

func TestAVideoAttachedByAnotherDuringTheReviewIsNotReplaced(t *testing.T) {
	f, hub, _ := newVideoFlow("x")
	pick := choose(t, f)
	hub.edit(otherVideo("abc"))
	if job := attachOnce(t, f, pick); job.Refused != "changed" || hub.writes != 0 {
		t.Fatalf("%+v %d", job, hub.writes)
	}
}

func TestAnotherVideoIsNeverReportedAsThisUpload(t *testing.T) {
	for _, head := range []string{"abc", "def"} {
		f, hub, _ := newVideoFlow("x")
		pick := choose(t, f)
		hub.beforeWrite, hub.refuse = func() { hub.edit(otherVideo(head)) }, errNoReply
		if job := attachOnce(t, f, pick); job.Result == pulls.VideoDone || job.Said == "" {
			t.Errorf("%s: %+v", head, job)
		}
		if job := attachOnce(t, f, pick); job.Result == pulls.VideoDone || hub.uploads != 1 {
			t.Errorf("%s の押し直し: %+v %d", head, job, hub.uploads)
		}
	}
}

func TestChoosingAgainAndCancelingKeepsTheTriedCopyForRetry(t *testing.T) {
	f, hub, _ := newVideoFlow("x")
	pick := choose(t, f)
	hub.downAfterWrite, hub.lose = true, context.DeadlineExceeded
	attachOnce(t, f, pick)
	hub.down, hub.downAfterWrite = false, false
	f.Cancel(choose(t, f))
	if job := attachOnce(t, f, pick); job.Result != pulls.VideoDone || hub.uploads != 1 {
		t.Fatalf("%+v %d", job, hub.uploads)
	}
}

func TestRetryingARemoveNeverDeletesAnotherVideo(t *testing.T) {
	f, hub, _ := newVideoFlow("x")
	attachOnce(t, f, choose(t, f))
	seen := VideoSeen(hub.body)
	hub.downAfterWrite, hub.lose = true, context.DeadlineExceeded
	removeSeen(t, f, seen)
	hub.down, hub.downAfterWrite, hub.lose = false, false, nil
	hub.edit(otherVideo("abc"))
	job := removeSeen(t, f, seen)
	if job.Result == pulls.VideoDone || job.Others != pulls.VideoEdited || hub.writes != 2 {
		t.Fatalf("%+v %d", job, hub.writes)
	}
}

func TestAVideoSwappedWhileConfirmingIsNotRemoved(t *testing.T) {
	f, hub, _ := newVideoFlow("x")
	attachOnce(t, f, choose(t, f))
	seen := VideoSeen(hub.body)
	hub.edit(otherVideo("abc"))
	if job := removeSeen(t, f, seen); job.Refused != pulls.VideoChanged || hub.writes != 1 {
		t.Fatalf("%+v %d", job, hub.writes)
	}
}

func TestRetryingAfterAnotherRemovedTheVideoNeverUploadsAgain(t *testing.T) {
	f, hub, _ := newVideoFlow("x")
	pick := choose(t, f)
	hub.downAfterWrite, hub.lose = true, context.DeadlineExceeded
	attachOnce(t, f, pick)
	hub.down, hub.downAfterWrite, hub.lose = false, false, nil
	hub.edit("x")
	job := attachOnce(t, f, pick)
	if job.Result != pulls.VideoUnchanged || job.Others != pulls.VideoEdited || hub.uploads != 1 || hub.body != "x" {
		t.Fatalf("%+v %d %q", job, hub.uploads, hub.body)
	}
}

func TestRetryingAfterGitHubRefusedUploadsAgain(t *testing.T) {
	f, hub, _ := newVideoFlow("x")
	pick := choose(t, f)
	hub.refuse = errNoReply
	attachOnce(t, f, pick)
	hub.refuse = nil
	if job := attachOnce(t, f, pick); job.Result != pulls.VideoDone || hub.uploads != 2 {
		t.Fatalf("%+v %d", job, hub.uploads)
	}
}

func TestClosingTheAppDropsTheCopies(t *testing.T) {
	f, _, files := newVideoFlow("x")
	pick := choose(t, f)
	f.Close()
	if _, has := f.Copied(pick); has || len(files.dropped) != 1 {
		t.Fatal(files.dropped)
	}
}
