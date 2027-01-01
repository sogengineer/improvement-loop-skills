//go:build darwin

//declscope:core

package boardhttp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/pullflow"
	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/videomake"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/makework"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
)

const (
	startedHead = "0f0f0f"
	wholeOrder  = `{"audience":{"who":"開発者","knows":["Go"]},"message":"速い","include":[{"id":"1","text":"a"}],"avoid":[],` +
		`"title":"一覧の読みが速くなりました","voice":{"speaker":"3","name":"声A"},"speed":1.1,"example":"例","note":null}`
)

// WHY: node は wakarium の代わり。声の書き出し先は --out の次の字
const makeNode = `
case "$1 $2" in
*/preflight.ts*) cat "$d/preflight" ;;
*/order.ts*) cat "$d/faults" ;;
*"/voice.ts list") echo '{"ok":true,"engine":"E","voices":[{"speaker":"3","name":"声A","license":"x"}]}' ;;
*"/voice.ts sample") printf 0123456789 > "$8"; echo '{"ok":true}' ;;
esac
`

type madeSite struct {
	*videoSite
	spawns, plugin string
	engine         *httptest.Server
}

func newMadeSite(t *testing.T) *madeSite {
	t.Helper()
	s := &madeSite{videoSite: newVideoSite(t)}
	dir := t.TempDir()
	s.spawns, s.plugin = filepath.Join(dir, "spawns"), filepath.Join(dir, "plugin")
	bin, claude := filepath.Join(dir, "bin"), filepath.Join(dir, "claude")
	s.engine = httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(s.engine.Close)
	for name, value := range map[string]string{"HOME": dir, "XDG_CACHE_HOME": filepath.Join(dir, "cache"), "CLAUDE_CONFIG_DIR": claude,
		"XDG_CONFIG_HOME": filepath.Join(dir, "config"), "TTS_URL": s.engine.URL, "PATH": bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"GH_TOKEN": "", "GITHUB_TOKEN": "", "GH_ENTERPRISE_TOKEN": "", "GITHUB_ENTERPRISE_TOKEN": ""} {
		t.Setenv(name, value)
	}
	for path, body := range map[string]string{
		filepath.Join(bin, "node"):                                     "#!/bin/sh\nd='" + dir + "'" + makeNode,
		filepath.Join(dir, "loopctl"):                                  "#!/bin/sh\necho \"$*\" >> '" + s.spawns + "'\n",
		filepath.Join(s.plugin, ".claude-plugin", "plugin.json"):       `{"version":"0.6.0"}`,
		filepath.Join(claude, "plugins", "installed_plugins.json"):     `{"plugins":{"wakarium@wakarium":[{"installPath":"` + s.plugin + `"}]}}`,
		filepath.Join(dir, "config", "improvement-loop", "board.json"): `{"filmClaudeToken":"film-token"}`,
		filepath.Join(dir, "preflight"):                                `{"items":[]}`,
		filepath.Join(dir, "faults"):                                   `{"errors":[]}`,
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	config := filepath.Join(dir, "config.yaml")
	body := "reports-dir: " + dir + "\nproject-dir: " + dir + "\nharness:\n  runner:\n    command: claude -p\n"
	s.write(config, body)
	given, err := settings.Read(config)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(settings.Pinned(given.Loop)), 0o700); err != nil {
		t.Fatal(err)
	}
	s.write(settings.Pinned(given.Loop), body)
	s.loops[0].Config = config
	s.server.Studio = func() (*makework.Studio, error) { return makework.NewStudio(filepath.Join(dir, "loopctl")) }
	return s
}

func (s *madeSite) post(body string) *httptest.ResponseRecorder {
	return s.ask(http.MethodPost, makePath+"?loop=a", body, nil)
}

func (s *madeSite) asking(lane string, number int) *httptest.ResponseRecorder {
	raw, err := json.Marshal(makeAsked{Act: makeAsk, Lane: lane, Number: number, Order: json.RawMessage(wholeOrder)})
	if err != nil {
		s.t.Fatal(err)
	}
	return s.post(string(raw))
}

func (s *madeSite) state() makeState {
	s.t.Helper()
	w := s.ask(http.MethodGet, makeStatusPath, "", nil)
	var got makeState
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != http.StatusOK {
		s.t.Fatalf("%d %s %v", w.Code, w.Body, err)
	}
	return got
}

func (s *madeSite) studio() *makework.Studio {
	s.t.Helper()
	studio, err := s.server.Studio()
	if err != nil {
		s.t.Fatal(err)
	}
	return studio
}

func (s *madeSite) spawned() []string {
	s.t.Helper()
	raw, err := os.ReadFile(s.spawns)
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSpace(string(raw)), "\n")
}

// WHY: 切り離したプロセスは別の所で走るので、起きた印と、ロックを放すのを待つ
func (s *madeSite) settled(count int) []string {
	s.t.Helper()
	for i := 0; i < 1000; i++ {
		if got := s.spawned(); len(got) >= count && !s.studio().Flow.Store.Working() {
			return got
		}
		clock.Sleep(5 * time.Millisecond)
	}
	s.t.Fatal("起こしたプロセスが終わらない", s.spawned())
	return nil
}

func sum(body []byte) string {
	got := sha256.Sum256(body)
	return hex.EncodeToString(got[:])
}

// WHY: 作業のプロセスが書く結果を置き、本物の照らしで「できた」にする
func (s *madeSite) made(lane string, number int) string {
	s.t.Helper()
	s.expect("頼む", s.asking(lane, number), 202, started)
	s.settled(1)
	studio := s.studio()
	id := s.state().Next.ID
	dir := studio.Flow.Store.Dir(id)
	order, err := os.ReadFile(filepath.Join(dir, "order.json"))
	if err != nil {
		s.t.Fatal(err)
	}
	film := filepath.Join(dir, "work-1", "film")
	if err := os.MkdirAll(filepath.Join(film, "out"), 0o700); err != nil {
		s.t.Fatal(err)
	}
	s.write(filepath.Join(film, "out", "video.mp4"), videoMP4)
	s.write(filepath.Join(film, "result.json"), `{"order_id":"`+id+`","order_sha":"`+sum(order)+`","outcome":"made",`+
		`"video":{"path":"out/video.mp4","sha256":"`+sum([]byte(videoMP4))+`"},`+
		`"used":{"title":"一覧の読みが速くなりました","voice":{"speaker":"3","name":"声A"},"speed":1.1},`+
		`"decisions":[{"field":"length","value":"2分","why":"短い"}],"differences":[],"scenes":[],"unchecked":[]}`)
	if err := studio.Flow.Head(id, startedHead); err != nil {
		s.t.Fatal(err)
	}
	if err := studio.Flow.Settle(id, nil, func() {}); err != nil {
		s.t.Fatal(err)
	}
	if got := s.state(); got.Status != videomake.StatusReady || got.Made.ID != id {
		s.t.Fatalf("できていない: %+v", got)
	}
	return id
}

func (s *madeSite) chooseMade(lane string, number int, id string) *httptest.ResponseRecorder {
	raw, err := json.Marshal(videoAsked{Lane: lane, Act: videoChooseMade, Number: number, ID: id})
	if err != nil {
		s.t.Fatal(err)
	}
	return s.ask(http.MethodPost, videoPath+"?loop=a", string(raw), nil)
}

func (s *madeSite) reviewed(lane string, number int, id string) string {
	s.t.Helper()
	w := s.chooseMade(lane, number, id)
	var review pullflow.VideoReview
	if err := json.Unmarshal(w.Body.Bytes(), &review); err != nil || w.Code != http.StatusOK || review.Pick == "" {
		s.t.Fatalf("%d %s %v", w.Code, w.Body, err)
	}
	return review.Pick
}

func TestOneSendStartsTheWorkAndReadingStartsNothing(t *testing.T) {
	s := newMadeSite(t)
	if got := s.state(); got.Status != videomake.StatusIdle || got.Made != nil || got.Next != nil || len(s.spawned()) != 0 {
		t.Fatalf("%+v %v", got, s.spawned())
	}
	s.expect("頼む", s.asking(mergedLane, 8), 202, started)
	got := s.settled(1)
	state := s.state()
	if len(got) != 1 || got[0] != "video work "+state.Next.ID || state.Next.Loop != "a" || state.Next.Repo != "owner/one" || state.Next.Number != 8 {
		t.Fatalf("%v %+v", got, state.Next)
	}
	if raw := s.ask(http.MethodGet, makeStatusPath, "", nil).Body.String(); strings.Contains(raw, "config.yaml") {
		t.Fatal("設定の場所を返した", raw)
	}
	s.expect("作っている間の頼み", s.asking(mergedLane, 8), 409, string(videomake.RefusedBusy))
	s.expect("作っている間のほかの PR の頼み", s.asking(openLane, 9), 409, string(videomake.RefusedBusy))
	if len(s.spawned()) != 1 {
		t.Fatal(s.spawned())
	}
}

func TestAFaultOrAMissingThingStartsNothingAndKeepsTheOrder(t *testing.T) {
	for name, one := range map[string]struct {
		file, body, want string
	}{
		"注文の誤り": {"faults", `{"errors":[{"field":"title","message":"長い"}]}`, `"field":"title"`},
		"足りない物": {"preflight", `{"items":[{"name":"ffmpeg","ok":false}]}`, `"name":"ffmpeg"`},
	} {
		s := newMadeSite(t)
		s.write(filepath.Join(filepath.Dir(s.plugin), one.file), one.body)
		w := s.asking(mergedLane, 8)
		if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), notReady) || !strings.Contains(w.Body.String(), one.want) {
			t.Fatalf("%s: %d %s", name, w.Code, w.Body)
		}
		got := s.state()
		if got.Status != videomake.StatusIdle || got.Last == nil || len(s.spawned()) != 0 {
			t.Fatalf("%s: %+v %v", name, got, s.spawned())
		}
	}
}

func TestAnEndedLoopAndAMergedPullAreTakenButAClosedOrAbandonedOneIsNot(t *testing.T) {
	s := newMadeSite(t)
	s.expect("打ち切って一覧に無い要求", s.asking("r1/none", 8), 404, refused)
	s.expect("ほかの要求の番号", s.asking(mergedLane, 7), 400, refused)
	id := s.made(mergedLane, 8)
	s.expect("ほかの PR の頼み", s.asking(openLane, 9), 409, string(videomake.RefusedOther))
	s.set("state", "CLOSED")
	s.expect("閉じた PR に付ける", s.chooseMade(mergedLane, 8, id), 409, string(pulls.VideoClosed))
	s.expect("消す", s.post(`{"act":"drop","id":"`+id+`"}`), 200, recorded)
}

func TestTheVideoCanBeDroppedByItsIDWhenTheRequestIsGone(t *testing.T) {
	s := newMadeSite(t)
	id := s.made(mergedLane, 8)
	dir := s.studio().Flow.Store.Dir(id)
	s.loops = nil
	s.expect("消す", s.ask(http.MethodPost, makePath+"?loop=gone", `{"act":"drop","id":"`+id+`"}`, nil), 200, recorded)
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("フォルダが残った", err)
	}
}

func TestTheProgressIsReturnedOnlyWhileWorking(t *testing.T) {
	s := newMadeSite(t)
	s.expect("頼む", s.asking(mergedLane, 8), 202, started)
	s.settled(1)
	stopped := s.state()
	if stopped.Status != videomake.StatusStopped || stopped.Next.Progress != nil {
		t.Fatalf("%+v", stopped.Next)
	}
	dir := s.studio().Flow.Store.Dir(stopped.Next.ID)
	lock, err := oslock.TryLock(filepath.Join(dir, "..", "..", "work.lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := lock.Close(); err != nil {
			t.Error(err)
		}
	}()
	got := s.state()
	if got.Status != videomake.StatusWorking || got.Next.Progress == nil || got.Next.Progress.Step != "reading" || got.Next.Progress.StartedAt == 0 {
		t.Fatalf("%+v", got.Next)
	}
}

func TestTheMadeVideoCanBeReadFromTheMiddle(t *testing.T) {
	s := newMadeSite(t)
	id := s.made(mergedLane, 8)
	w := s.ask(http.MethodGet, makeFilePath+"?id="+id, "", func(r *http.Request) { r.Header.Set("Range", "bytes=4-7") })
	if w.Code != http.StatusPartialContent || w.Body.String() != "ftyp" || w.Header().Get("Content-Type") != "video/mp4" {
		t.Fatalf("%d %q %v", w.Code, w.Body, w.Header())
	}
	if code := s.ask(http.MethodGet, makeFilePath+"?id=other", "", nil).Code; code != http.StatusNotFound {
		t.Fatal(code)
	}
}

func TestAttachingRemovesTheWorkOnlyWhenTheVideoIsOnThePull(t *testing.T) {
	s := newMadeSite(t)
	id := s.made(mergedLane, 8)
	dir := s.studio().Flow.Store.Dir(id)
	pick := s.reviewed(mergedLane, 8, id)
	if found, err := filepath.Glob(filepath.Join(dir, "copy", "*", "*.mp4")); err != nil || len(found) != 1 || s.kept() != 0 {
		t.Fatal("写しが動画のフォルダの中でない", found, err, s.kept())
	}
	s.set("down", "")
	s.expect("付ける", s.send(mergedLane, string(pullflow.VideoAttach), 8, pick), 202, started)
	if job := s.done(mergedLane); job.Result == pulls.VideoDone {
		t.Fatalf("%+v", job)
	}
	if s.state().Status != videomake.StatusReady {
		t.Fatal("付けられなかったのに消えた")
	}
	if err := os.Remove(filepath.Join(s.dir, "down")); err != nil {
		t.Fatal(err)
	}
	s.set("hold", "")
	s.expect("付ける", s.send(mergedLane, string(pullflow.VideoAttach), 8, pick), 202, started)
	s.expect("付けている間の消す", s.post(`{"act":"drop","id":"`+id+`"}`), 409, string(videomake.RefusedAttaching))
	s.expect("付けている間の作り直し", s.post(`{"act":"remake","lane":"r1/乙","number":8,"id":"`+id+`","order":`+wholeOrder+`}`), 409, string(videomake.RefusedAttaching))
	if err := os.Remove(filepath.Join(s.dir, "hold")); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 1000 && s.state().Made != nil; i++ {
		clock.Sleep(5 * time.Millisecond)
	}
	if got := s.state(); got.Status != videomake.StatusIdle || got.Last == nil {
		t.Fatalf("%+v", got)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("作った物が残った", err)
	}
	if body := s.read("body"); !strings.Contains(body, "head="+startedHead+" ") {
		t.Fatalf("%q", body)
	}
}

func TestAttachingStopsAnEngineLeftByACrashedGuard(t *testing.T) {
	s := newMadeSite(t)
	id := s.made(mergedLane, 8)
	pick := s.reviewed(mergedLane, 8, id)
	left := filepath.Join(s.studio().Flow.Store.Dir(id), "..", "..", "engine")
	if err := os.MkdirAll(left, 0o700); err != nil {
		t.Fatal(err)
	}
	orphan := exec.Command("/bin/sleep", "60")
	orphan.Dir = left
	if err := orphan.Start(); err != nil {
		t.Fatal(err)
	}
	s.expect("付ける", s.send(mergedLane, string(pullflow.VideoAttach), 8, pick), 202, started)
	if err := orphan.Wait(); err == nil {
		t.Fatal("止められていない")
	}
	s.done(mergedLane)
}

func TestTheSampleIsHeardAfterTheEngineStopsAndReadingNeverMakesIt(t *testing.T) {
	s := newMadeSite(t)
	path := makeVoicePath + "?speaker=3&speed=1.1"
	if code := s.ask(http.MethodGet, path, "", nil).Code; code != http.StatusNotFound || len(s.spawned()) != 0 {
		t.Fatal("読む口で作り始めた", code, s.spawned())
	}
	const sample = `{"act":"sample","speaker":"3","speed":1.1}`
	if w := s.post(`{"act":"voices"}`); w.Code != 200 || !strings.Contains(w.Body.String(), "声A") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := s.post(sample); !strings.Contains(w.Body.String(), samplePending) || len(s.settled(1)) != 1 {
		t.Fatalf("%s %v", w.Body, s.spawned())
	}
	if err := s.studio().MakeSample(context.Background(), "3", 1.1); err != nil {
		t.Fatal(err)
	}
	s.engine.Close()
	if w := s.post(sample); !strings.Contains(w.Body.String(), `"result":"`+sampleReady+`"`) {
		t.Fatalf("%s", w.Body)
	}
	w := s.ask(http.MethodGet, path, "", func(r *http.Request) { r.Header.Set("Range", "bytes=2-4") })
	if w.Code != http.StatusPartialContent || w.Body.String() != "234" || w.Header().Get("Content-Type") != "audio/wav" {
		t.Fatalf("%d %q %v", w.Code, w.Body, w.Header())
	}
}

func TestReadingTheStateGivesOnlyTheKeptVoices(t *testing.T) {
	s := newMadeSite(t)
	if got := s.state().Voices; len(got.Voices) != 0 {
		t.Fatalf("読むだけでエンジンに聞いた: %+v", got)
	}
	s.post(`{"act":"voices"}`)
	if got := s.state().Voices; len(got.Voices) != 1 {
		t.Fatalf("控えた一覧が返らない: %+v", got)
	}
}

func TestWithNoKeptListTheVoicesDoorStartsOneToGetIt(t *testing.T) {
	s := newMadeSite(t)
	s.engine.Close()
	if w := s.post(`{"act":"voices"}`); w.Code != 200 || !strings.Contains(w.Body.String(), samplePending) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if got := s.settled(1); got[0] != "video sample  1" {
		t.Fatalf("%q", got)
	}
}
