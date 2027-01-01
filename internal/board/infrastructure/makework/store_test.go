//declscope:core

package makework

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/makeflow"
	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/videomake"
)

const (
	helperEnv = "MAKEWORK_ASK_HELPER"
	answer    = "answer="
)

const (
	fullOrder = `{"audience":{"who":"新しい人","knows":["PR"]},"message":"速くなる","include":[{"id":"1","text":"a"}],"avoid":["秘密"],` +
		`"title":"一覧の読みが速くなりました","voice":{"speaker":"3","name":"声A"},"speed":1.1,"example":"例","note":"短く"}`
	openOrder = `{"audience":{"who":null,"knows":null},"message":null,"include":null,"avoid":null,"title":null,"voice":null,"speed":null,"example":null,"note":null}`
	noneOrder = `{"audience":{"who":null,"knows":[]},"message":null,"include":[],"avoid":[],"title":null,"voice":null,"speed":null,"example":null,"note":null}`
)

func newTestStore(t *testing.T) (makeflow.Store, string) {
	t.Helper()
	base := t.TempDir()
	t.Setenv("XDG_STATE_HOME", base)
	made, err := NewStore()
	if err != nil {
		t.Fatal(err)
	}
	return made, filepath.Join(base, "improvement-loop", "video")
}

func testOrder(t *testing.T, raw string) videomake.Order {
	t.Helper()
	order, err := ParseOrder([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return order
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func sameJSON(t *testing.T, want, got []byte) {
	t.Helper()
	var a, b any
	if err := json.Unmarshal(want, &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(got, &b); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Errorf("中身が変わった:\n%s\n%s", want, got)
	}
}

// WHY: 「おまかせ」の null と「無し」の空の並びを取り違えると、決めたことの照らしが変わる
func TestOrderKeepsEveryFieldAsItWasAsked(t *testing.T) {
	for _, raw := range []string{fullOrder, openOrder, noneOrder} {
		sameJSON(t, []byte(raw), testOrder(t, raw).Raw())
	}
}

func TestOrderRefusesUnknownFieldsAndBlankValues(t *testing.T) {
	for _, raw := range []string{
		`{"path":"/etc/passwd"}`, `{"length":60}`, `{"audience":{"extra":1}}`, `{"voice":{"host":"x"}}`,
		`{"title":""}`, `{"speed":0}`, `{"voice":{"speaker":"","name":"a"}}`, `[]`, `{`,
	} {
		if _, err := ParseOrder([]byte(raw)); err == nil {
			t.Errorf("通した: %s", raw)
		}
	}
}

func TestStateIsReadBackAsSaved(t *testing.T) {
	s, dir := newTestStore(t)
	empty, err := s.Load()
	if err != nil || empty.Current() != "" {
		t.Fatal("初めは何も持たない", err)
	}
	target := videomake.NewTarget("loop", "o/r", 1)
	failure := videomake.NewFailure(videomake.KindQuota, "f", "m", true)
	order := testOrder(t, fullOrder)
	made := videomake.NewJob("v1", target, order).Sealed("s1").Headed("h1").Filmed("out/a.mp4", "d", []byte(`{"scenes":[1]}`))
	next := videomake.NewJob("v2", target, testOrder(t, noneOrder)).Sealed("s2").Failed(&failure)
	saved := videomake.NewState(&made, &next, &next)
	if err := s.Save(saved); err != nil {
		t.Fatal(err)
	}
	read, err := s.Load()
	if err != nil || !reflect.DeepEqual(read, saved) {
		t.Fatalf("読み戻せない: %v\n%+v\n%+v", err, read, saved)
	}
	write(t, filepath.Join(dir, stateName), `{"schema":2}`)
	if _, err := s.Load(); err == nil {
		t.Fatal("知らない版を読んだ")
	}
}

func TestOpenWritesTheOrderOutsideTheFilmFolder(t *testing.T) {
	s, _ := newTestStore(t)
	sha, err := s.Open("v1", testOrder(t, fullOrder))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(s.Dir("v1"), orderName))
	if err != nil || digest(raw) != sha {
		t.Fatal("指紋が注文と合わない", err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got["order_id"] != "v1" || got["kind"] != "new" || got["version"] != 1.0 || got["material_dir"] != filepath.Join(s.Dir("v1"), "material") ||
		got["max_bytes"] != float64(videomake.MaxBytes) || got["title"] != "一覧の読みが速くなりました" || len(got) != 14 {
		t.Fatalf("注文の形が違う: %s", raw)
	}
}

func TestRemoveNeverLeavesTheJobsFolder(t *testing.T) {
	s, dir := newTestStore(t)
	write(t, filepath.Join(dir, jobsDir, "v1", "tmp", "a"), "a")
	for _, id := range []string{"", ".", "..", "../x", "v1/..", "/tmp"} {
		if s.Remove(id) == nil {
			t.Errorf("%q を消した", id)
		}
	}
	if ids, err := s.Jobs(); err != nil || !slices.Equal(ids, []string{"v1"}) {
		t.Fatal(ids, err)
	}
	if err := s.Remove("v1"); err != nil {
		t.Fatal(err)
	}
	if ids, err := s.Jobs(); err != nil || len(ids) != 0 {
		t.Fatal(ids, err)
	}
}

func TestFilesOutsideTheJobFolderAreNeverRead(t *testing.T) {
	s, _ := newTestStore(t)
	outside := filepath.Join(t.TempDir(), "secret")
	write(t, outside, `{"outcome":"made"}`)
	film := filepath.Join(s.Dir("v1"), "work-1", "film")
	write(t, filepath.Join(film, "out", "a.mp4"), "movie")
	for name, to := range map[string]string{"link.mp4": outside, "dir": filepath.Dir(outside)} {
		if err := os.Symlink(to, filepath.Join(film, "out", name)); err != nil {
			t.Fatal(err)
		}
	}
	full, file, ok := s.Video("v1", "out/a.mp4")
	if !ok || !strings.HasSuffix(full, "a.mp4") || file != videomake.NewFile(5, digest([]byte("movie"))) {
		t.Fatal("中の動画を読めない", full, file, ok)
	}
	for _, path := range []string{"out/link.mp4", "out/dir/secret", outside, "../order.json", "out/../../../work-1/film/out/a.mp4", "out", "none"} {
		if _, _, ok := s.Video("v1", path); ok {
			t.Errorf("%q を読んだ", path)
		}
	}
	if err := os.Symlink(outside, filepath.Join(film, "result.json")); err != nil {
		t.Fatal(err)
	}
	if s.Report("v1") != nil {
		t.Error("外を指す結果を読んだ")
	}
	if err := s.Forget("v1"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatal("外のファイルを消した", err)
	}
}

// WHY: wakarium の結果の欄の名が変わると、できた動画がいつも止まって見える
func TestAReportOfWakariumIsJudgedAgainstTheOrder(t *testing.T) {
	s, _ := newTestStore(t)
	order := testOrder(t, fullOrder)
	state, _ := videomake.NewState(nil, nil, nil).Ask("v1", videomake.NewTarget("loop", "o/r", 1), order)
	state = state.Sealed("v1", "sealed")
	report := `{"version":1,"order_id":"v1","order_sha":"sealed","outcome":"made","video":{"path":"out/a.mp4","sha256":"d","bytes":1},` +
		`"used":{"title":"一覧の読みが速くなりました","voice":{"speaker":"3","name":"声A","engine":"e"},"speed":1.1},` +
		`"decisions":[{"field":"length","value":"1分","why":"w"}],"differences":[{"asked":"頼んだこと","did":"したこと","why":"理由"}],` +
		`"scenes":[{"start_sec":0,"caption":"文"}],"error":null}`
	path := filepath.Join(s.Dir("v1"), "work-1", reportName)
	write(t, path, report)
	made, failure, passed := state.Judge("v1", s.Report("v1"), videomake.NewFile(1, "d"))
	if !passed {
		t.Fatalf("注文どおりの結果を断った: %+v", failure)
	}
	for _, kept := range []string{"頼んだこと", "したこと", "理由", "文"} {
		if !strings.Contains(string(made.Notes()), kept) {
			t.Errorf("%s が落ちた: %s", kept, made.Notes())
		}
	}
	for _, blank := range []string{`"value":"1分"`, `"why":"w"`} {
		write(t, path, strings.Replace(report, blank, blank[:strings.Index(blank, ":")]+`:""`, 1))
		if _, _, passed := state.Judge("v1", s.Report("v1"), videomake.NewFile(1, "d")); passed {
			t.Errorf("中身の無い決めたことが通った: %s", blank)
		}
	}
	write(t, path, `{"order_id":"v1","order_sha":"sealed","outcome":"failed","error":{"kind":"voice_unavailable","field":"voice","message":"声が無い","resumable":false}}`)
	_, failure, passed = state.Judge("v1", s.Report("v1"), videomake.NewFile(0, ""))
	if passed || failure != videomake.NewFailure("voice_unavailable", "voice", "声が無い", false) {
		t.Fatalf("理由が落ちた: %+v", failure)
	}
	write(t, path, "{")
	if s.Report("v1") != nil {
		t.Fatal("読めない結果を返した")
	}
}

func TestAttachLockIsHeldByOne(t *testing.T) {
	s, _ := newTestStore(t)
	release, ok := s.HoldAttach()
	if !ok || !s.Attaching() || s.Working() {
		t.Fatal("取れない")
	}
	if _, again := s.HoldAttach(); again {
		t.Fatal("2つ取れた")
	}
	release()
	if s.Attaching() {
		t.Fatal("放せない")
	}
}

// WHY: 下の試験が別のプロセスとして起こす
func TestAskFromAnotherProcess(t *testing.T) {
	if os.Getenv(helperEnv) == "" {
		t.Skip("別のプロセスとして起こされたときだけ動く")
	}
	s, err := NewStore()
	if err != nil {
		t.Fatal(err)
	}
	flow := &makeflow.Flow{Store: s, Start: func(string) error { return nil }, Halt: func(string) error { return nil }}
	refused, err := flow.Ask(videomake.NewTarget("loop", "o/r", 1), testOrder(t, openOrder))
	if err != nil {
		t.Fatal(err)
	}
	t.Log(answer + string(refused) + ";")
}

func TestOnlyOneOfSimultaneousAsksStarts(t *testing.T) {
	s, dir := newTestStore(t)
	release, err := s.Gate()
	if err != nil {
		t.Fatal(err)
	}
	var children []*exec.Cmd
	var outputs []*bytes.Buffer
	for len(children) < 4 {
		child := exec.Command(os.Args[0], "-test.run=^TestAskFromAnotherProcess$", "-test.v")
		child.Env = append(os.Environ(), helperEnv+"=1")
		out := &bytes.Buffer{}
		child.Stdout, child.Stderr = out, out
		if err := child.Start(); err != nil {
			t.Fatal(err)
		}
		children, outputs = append(children, child), append(outputs, out)
	}
	release()
	accepted := 0
	for i, child := range children {
		if err := child.Wait(); err != nil {
			t.Fatal(err, outputs[i])
		}
		_, after, found := strings.Cut(outputs[i].String(), answer)
		if !found {
			t.Fatal("返事が無い", outputs[i])
		}
		if strings.HasPrefix(after, ";") {
			accepted++
		}
	}
	entries, err := os.ReadDir(filepath.Join(dir, jobsDir))
	if accepted != 1 || err != nil || len(entries) != 1 {
		t.Fatalf("始まったのが %d 件、フォルダが %d 個: %v", accepted, len(entries), err)
	}
}
