//declscope:core

package boardhttp

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/board/application/pullflow"
	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/boardrecord"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/pullwrite"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/source"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
)

const (
	videoAssetURL = "https://github.com/user-attachments/assets/v1"
	videoHuman    = "人の本文\n"
	mergedLane    = "r1/乙"
	openLane      = "r1/丙"
)

func videoBox(kind string, body ...string) string {
	inside := strings.Join(body, "")
	return string(binary.BigEndian.AppendUint32(nil, uint32(len(inside)+8))) + kind + inside
}

// WHY: 映像のトラックと中身の無いファイルは断られるので、通る見本は一通りの箱を持つ
var videoMP4 = videoBox("ftyp", "isom0123456789ab") + videoBox("mdat", "frame") + videoBox("moov", videoBox("mvhd", "0000"),
	videoBox("trak", videoBox("mdia", videoBox("hdlr", "\x00\x00\x00\x00\x00\x00\x00\x00vide"),
		videoBox("minf", videoBox("stbl", videoBox("stsd", "\x00\x00\x00\x00\x00\x00\x00\x01"))))))

// WHY: 本物の gh が PATH に残ると試験が GitHub へ書くので、偽の gh を必ず先頭に置く
const videoGH = `
case "$*" in
*"pr edit --help"*) [ -f "$d/old" ] || echo "  --attach" ;;
*"pr edit"*)
	printf '%s\n' "$*" >> "$d/sends"
	while [ -f "$d/hold" ]; do sleep 0.01; done
	if [ "$7" = - ]; then cat > "$d/body"; else sed "s#!\[\]($9)#$url#" body.md > "$d/body"; fi
	[ ! -f "$d/lose" ] || exit 1 ;;
*graphql*)
	[ ! -f "$d/down" ] || exit 1
	body=$(awk '{printf "%s\\n", $0}' "$d/body")
	state=$(cat "$d/state")
	edits=
	i=0
	total=0
	[ ! -f "$d/sends" ] || total=$(wc -l < "$d/sends")
	while [ "$i" -lt "$total" ]; do
		i=$((i+1))
		edits="$edits${edits:+,}{\"id\":\"e$i\",\"createdAt\":\"2026-02-01T00:00:00Z\",\"editor\":{\"isViewer\":true}}"
	done
	out=
	for n in 7 8 9; do
		node="\"p$n\":{\"number\":$n,\"url\":\"u\",\"state\":\"$state\",\"isDraft\":false,\"mergeable\":\"MERGEABLE\",\"headRefOid\":\"$head\""
		node="$node,\"baseRefName\":\"main\",\"isMergeQueueEnabled\":false,\"changedFiles\":1,\"createdAt\":\"2026-01-02T03:04:05Z\""
		node="$node,\"commits\":{\"nodes\":[{\"commit\":{\"statusCheckRollup\":null}}]},\"title\":\"t\",\"body\":\"$body\""
		node="$node,\"additions\":1,\"deletions\":1,\"repository\":{\"isPrivate\":false}"
		node="$node,\"userContentEdits\":{\"pageInfo\":{\"hasNextPage\":false},\"nodes\":[$edits]}}"
		out="$out${out:+,}$node"
	done
	printf '%s' "{\"data\":{\"repository\":{$out}}}" ;;
esac
`

type videoSite struct {
	*appSite
	dir, copies, path string
}

func newVideoSite(t *testing.T) *videoSite {
	t.Helper()
	base, _ := pullSite(t, loopOn("a", "owner/one"), loopOn("l", "local:x"))
	s := &videoSite{appSite: &appSite{site: base}, dir: t.TempDir(), copies: t.TempDir()}
	s.path = filepath.Join(t.TempDir(), "demo.mp4")
	bin := t.TempDir()
	s.write(s.path, videoMP4)
	s.set("body", videoHuman)
	s.set("state", "OPEN")
	s.write(filepath.Join(bin, "gh"), "#!/bin/sh\nd='"+s.dir+"'\nurl='"+videoAssetURL+"'\nhead='"+changeHead+"'"+videoGH)
	if err := os.Chmod(filepath.Join(bin, "gh"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TMPDIR", s.copies)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	gh := &source.GitHub{}
	s.server.GitHub = gh
	s.server.Flow = &pullflow.Flow{GitHub: pullwrite.New(gh, io.Discard), Record: boardrecord.New(), Theme: s.server.Held,
		Needed: source.ApproveNeeded, Now: clock.Now, Wait: clock.Wait}
	s.server.Video = &pullflow.VideoFlow{GitHub: pullwrite.NewVideo(gh, io.Discard), Files: pullwrite.NewVideoFiles(), Wait: clock.Wait}
	s.server.PickVideo = func() (string, error) { return s.path, nil }
	s.open(t)
	ctx, cancel := context.WithCancel(context.Background())
	var running errgroup.Group
	running.SetLimit(1)
	running.Go(func() error {
		s.server.RunVideos(ctx)
		return nil
	})
	t.Cleanup(func() {
		cancel()
		if err := running.Wait(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func (s *videoSite) write(path, text string) {
	s.t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		s.t.Fatal(err)
	}
}

func (s *videoSite) set(name, text string) {
	s.t.Helper()
	s.write(filepath.Join(s.dir, name), text)
}

func (s *videoSite) read(name string) string {
	s.t.Helper()
	raw, err := os.ReadFile(filepath.Join(s.dir, name))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		s.t.Fatal(err)
	}
	return string(raw)
}

func (s *videoSite) sends() int { return strings.Count(s.read("sends"), "\n") }

func (s *videoSite) uploads() int { return strings.Count(s.read("sends"), "--attach") }

func (s *videoSite) kept() int {
	s.t.Helper()
	found, err := os.ReadDir(s.copies)
	if err != nil {
		s.t.Fatal(err)
	}
	return len(found)
}

func videoBody(lane, act string, number int, pick string) string {
	raw, _ := json.Marshal(videoAsked{Lane: lane, Act: act, Number: number, Pick: pick}) // WHY: 字と数だけなので失敗しない
	return string(raw)
}

func (s *videoSite) send(lane, act string, number int, pick string) *httptest.ResponseRecorder {
	return s.ask(http.MethodPost, videoPath+"?loop=a", videoBody(lane, act, number, pick), nil)
}

func (s *videoSite) picked(lane string, number int) string {
	s.t.Helper()
	w := s.send(lane, videoChoose, number, "")
	var review pullflow.VideoReview
	if err := json.Unmarshal(w.Body.Bytes(), &review); err != nil || w.Code != http.StatusOK || review.Pick == "" || review.Name != "demo.mp4" {
		s.t.Fatalf("%d %s %v", w.Code, w.Body, err)
	}
	return review.Pick
}

func (s *videoSite) job(lane string) (videoState, bool) {
	s.t.Helper()
	w := s.ask(http.MethodGet, videoStatusPath+"?loop=a&lane="+url.QueryEscape(lane), "", nil)
	var got videoStates
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != http.StatusOK {
		s.t.Fatalf("%d %s %v", w.Code, w.Body, err)
	}
	if len(got.Jobs) == 0 {
		return videoState{}, false
	}
	return got.Jobs[0], true
}

// WHY: 仕事は別の所で終わるので、結果が出るまで読み直す
func (s *videoSite) done(lane string) videoState {
	s.t.Helper()
	for i := 0; i < 1000; i++ {
		if job, has := s.job(lane); has && !job.Working {
			return job
		}
		clock.Sleep(5 * time.Millisecond)
	}
	s.t.Fatal("作業が終わらない")
	return videoState{}
}

func TestVideoPathsAreOnlyInTheApp(t *testing.T) {
	browser := newSite(t)
	browser.expect("ブラウザ版の送る口", browser.post(videoPath, videoBody("r1", videoChoose, 1, ""), nil), 405, refused)
	for _, path := range []string{videoStatusPath, videoFilePath} {
		got, unknown := browser.get(path), browser.get("/none")
		if got.Code != unknown.Code || got.Body.String() != unknown.Body.String() {
			t.Errorf("%s: %d %s", path, got.Code, got.Body)
		}
	}
}

func TestVideoIsOnlyTakenForWaitingOrMergedPullsOfThatRequest(t *testing.T) {
	s := newVideoSite(t)
	opened := 0
	s.server.PickVideo = func() (string, error) { opened++; return "", nil }
	for name, one := range map[string]struct {
		loop, lane string
		number     int
		code       int
	}{
		"ほかの要求の番号":    {"a", mergedLane, 7, 400},
		"無い要求":        {"a", "r1/none", 7, 404},
		"無いループ":       {"z", mergedLane, 8, 404},
		"GitHub でない所": {"l", "r1/甲", 7, 400},
	} {
		s.expect(name, s.ask(http.MethodPost, videoPath+"?loop="+one.loop, videoBody(one.lane, videoChoose, one.number, ""), nil), one.code, refused)
	}
	if opened != 0 {
		t.Fatalf("断った要求で選ぶ窓を開いた: %d", opened)
	}
	s.expect("窓でやめる", s.send(mergedLane, videoChoose, 8, ""), 200, videoCanceled)
	s.expect("知らない操作", s.send(mergedLane, "steal", 8, ""), 400, refused)
}

func TestVideoRefusesAFilePathFromTheScreenAndTheGuard(t *testing.T) {
	s := newVideoSite(t)
	s.expect("場所の欄", s.ask(http.MethodPost, videoPath+"?loop=a", `{"lane":"r1/乙","act":"choose","number":8,"path":"/etc/hosts"}`, nil), 400, refused)
	s.expect("合言葉が無い", s.ask(http.MethodPost, videoPath+"?loop=a", videoBody(mergedLane, videoChoose, 8, ""), setHeader(tokenHeader)), 403, refused)
	other := s.ask(http.MethodGet, videoFilePath+"?pick=x", "", func(r *http.Request) { r.Host = "evil.example" })
	if other.Code != http.StatusForbidden {
		t.Errorf("Host の確かめ: %d", other.Code)
	}
	if s.sends() != 0 || s.kept() != 0 {
		t.Fatal("断った要求で書いた")
	}
}

func TestNothingIsUploadedUntilAttachIsPressed(t *testing.T) {
	s := newVideoSite(t)
	pick := s.picked(mergedLane, 8)
	if s.sends() != 0 {
		t.Fatal("押す前に書いた")
	}
	part := s.ask(http.MethodGet, videoFilePath+"?pick="+pick, "", func(r *http.Request) { r.Header.Set("Range", "bytes=12-14") })
	if part.Code != http.StatusPartialContent || part.Body.String() != "012" || part.Header().Get("Content-Type") != "video/mp4" {
		t.Fatalf("%d %q %v", part.Code, part.Body, part.Header())
	}
	s.expect("別の PR の選びで付ける", s.send("r1/甲", string(pullflow.VideoAttach), 7, pick), 409, string(pulls.VideoNoPick))
	s.expect("知らない選び", s.send(mergedLane, string(pullflow.VideoAttach), 8, "x"), 409, string(pulls.VideoNoPick))
	s.expect("やめる", s.send("", videoCancel, 0, pick), 200, recorded)
	if code := s.ask(http.MethodGet, videoFilePath+"?pick="+pick, "", nil).Code; code != http.StatusNotFound || s.kept() != 0 || s.sends() != 0 {
		t.Fatalf("%d %d %d", code, s.kept(), s.sends())
	}
}

func TestEachRefusalUploadsNothingAndSaysWhy(t *testing.T) {
	for name, one := range map[string]struct {
		set  func(*videoSite)
		want pulls.VideoRefusal
	}{
		"目印が片方だけ": {func(s *videoSite) { s.set("body", "<!-- loop-board:video:end -->\n") }, pulls.VideoMarksBad},
		"閉じた PR":  {func(s *videoSite) { s.set("state", "CLOSED") }, pulls.VideoClosed},
		"古い gh":   {func(s *videoSite) { s.set("old", "") }, pulls.VideoOldGH},
		"本文が読めない": {func(s *videoSite) { s.set("down", "") }, pulls.VideoUnreadable},
		"MP4 でない": {func(s *videoSite) { s.write(s.path, "GIF89a------------") }, pulls.VideoNotMP4},
		"空":       {func(s *videoSite) { s.write(s.path, "") }, pulls.VideoEmpty},
		"100MB 超": {func(s *videoSite) {
			if err := os.Truncate(s.path, pulls.VideoSizeLimit+1); err != nil {
				s.t.Fatal(err)
			}
		}, pulls.VideoTooLarge},
	} {
		s := newVideoSite(t)
		one.set(s)
		s.expect(name, s.send(mergedLane, videoChoose, 8, ""), 409, string(one.want))
		if s.sends() != 0 || s.kept() != 0 {
			t.Errorf("%s: 書いたか写しを残した %d %d", name, s.sends(), s.kept())
		}
	}
	s := newVideoSite(t)
	s.server.PickVideo = func() (string, error) { return "", errors.New("窓を開けない") }
	s.expect("窓を開けない", s.send(mergedLane, videoChoose, 8, ""), 500, failed)
}

func TestAttachKeepsGoingAfterTheScreenLeavesAndTakesOnlyOneAtATime(t *testing.T) {
	s := newVideoSite(t)
	s.set("hold", "")
	s.set("lose", "")
	pick := s.picked(mergedLane, 8)
	gone, leave := context.WithCancel(context.Background())
	w := s.ask(http.MethodPost, videoPath+"?loop=a", videoBody(mergedLane, string(pullflow.VideoAttach), 8, pick),
		func(r *http.Request) { *r = *r.WithContext(gone) })
	leave()
	s.expect("受け付ける", w, 202, started)
	for name, act := range map[string]string{"2つ目の付ける": string(pullflow.VideoAttach), "作業中の外す": string(pullflow.VideoRemove), "作業中の選ぶ": videoChoose} {
		s.expect(name, s.send(mergedLane, act, 8, pick), 409, string(pulls.VideoBusy))
	}
	if job, has := s.job(mergedLane); !has || !job.Working {
		t.Fatalf("%+v", job)
	}
	if err := os.Remove(filepath.Join(s.dir, "hold")); err != nil {
		t.Fatal(err)
	}
	if job := s.done(mergedLane); job.Result != pulls.VideoDone || job.Number != 8 || s.uploads() != 1 {
		t.Fatalf("返事が無くても読み直して決める: %+v %d", job, s.uploads())
	}
}

func TestDetachingUploadsNothingAndMergeJudgementNeverChanges(t *testing.T) {
	s := newVideoSite(t)
	type judged struct {
		Draft   bool
		Approve boardview.Approval
		Blocked string
	}
	look := func() (judged, pulls.VideoState) {
		t.Helper()
		w := s.ask(http.MethodGet, themePullsPath+"?loop=a&lane="+url.QueryEscape(openLane), "", nil)
		var got boardview.ThemePulls
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || len(got.Pulls) != 1 {
			t.Fatalf("%d %s %v", w.Code, w.Body, err)
		}
		p := got.Pulls[0]
		return judged{p.Draft, *p.Approve, p.Blocked}, p.Video
	}
	before, none := look()
	s.expect("付ける", s.send(openLane, string(pullflow.VideoAttach), 9, s.picked(openLane, 9)), 202, started)
	s.done(openLane)
	attached, shown := look()
	removing, _ := json.Marshal(videoAsked{Lane: openLane, Act: string(pullflow.VideoRemove), Number: 9, Seen: pullflow.VideoSeen(s.read("body"))}) // WHY: 字と数だけなので失敗しない
	s.expect("外す", s.ask(http.MethodPost, videoPath+"?loop=a", string(removing), nil), 202, started)
	if job := s.done(openLane); job.Result != pulls.VideoDone || job.Act != pullflow.VideoRemove {
		t.Fatalf("%+v", job)
	}
	after, gone := look()
	if s.read("body") != videoHuman || s.uploads() != 1 || s.sends() != 2 {
		t.Fatalf("%q %d %d", s.read("body"), s.uploads(), s.sends())
	}
	if none != pulls.VideoNone || shown != pulls.VideoAttached || gone != pulls.VideoNone {
		t.Fatalf("%v %v %v", none, shown, gone)
	}
	if attached != before || after != before {
		t.Fatalf("判定が変わった: %+v %+v %+v", before, attached, after)
	}
}

func TestAFileThatIsNotAWholeMP4IsRefused(t *testing.T) {
	for name, content := range map[string]string{
		"形の名の後で切れた": "\x00\x00\x00\x18ftypisom",
		"ftyp だけ":   videoMP4[:24],
		"空の moov":   videoMP4[:24] + videoBox("moov"),
		"中身の途中で切れた": videoMP4 + "\x00\x00\x10\x00mdat",
		"画像の形":      "\x00\x00\x00\x18ftypavif0123456789ab\x00\x00\x00\x08moov",
	} {
		s := newVideoSite(t)
		s.write(s.path, content)
		s.expect(name, s.send(mergedLane, videoChoose, 8, ""), 409, string(pulls.VideoNotMP4))
		if s.kept() != 0 {
			t.Error(name, "写しを残した")
		}
	}
}

func TestClosingTheAppDropsTheChosenCopies(t *testing.T) {
	s := newVideoSite(t)
	s.picked(mergedLane, 8)
	if s.kept() != 1 {
		t.Fatal(s.kept())
	}
	s.server.CloseVideos()
	(&Server{}).CloseVideos()
	if s.kept() != 0 {
		t.Fatal(s.kept())
	}
}
