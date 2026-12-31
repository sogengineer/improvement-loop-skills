//declscope:core

package source

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"golang.org/x/sync/errgroup"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

func userConfigAt(t *testing.T, body string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	path := filepath.Join(home, "improvement-loop", "board.json")
	if body != "" {
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(body), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func decoded(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	// WHY: 数を float64 で読むと大きな整数が丸まり、書き換わっても同じに見える
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&out); err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	return out
}

func TestAddLoopsCreatesAPrivateFileAndAddsOnce(t *testing.T) {
	path := userConfigAt(t, "")
	dir := t.TempDir()
	for _, given := range []string{dir, dir + "/", dir} {
		if err := AddLoops(given); err != nil {
			t.Fatal(err)
		}
	}
	if user, err := readUserConfig(); err != nil || !slices.Equal(user.Loops, []string{dir}) {
		t.Fatalf("足したフォルダ: %v %v", user.Loops, err)
	}
	for name, want := range map[string]os.FileMode{path: 0o600, filepath.Dir(path): 0o700} {
		if info, err := os.Stat(name); err != nil || info.Mode().Perm() != want {
			t.Errorf("%s の許可: %v %v", name, info.Mode(), err)
		}
	}
	if err := AddLoops(""); err == nil {
		t.Error("空の指定を足した")
	}
}

func TestAddLoopsTellsALockItCannotOpenInEnglish(t *testing.T) {
	path := userConfigAt(t, "")
	if err := os.MkdirAll(path+".lock", 0o700); err != nil {
		t.Fatal(err)
	}
	err := AddLoops(t.TempDir())
	if err == nil {
		t.Fatal("ロックを開けないのに足した")
	}
	var cause *fs.PathError
	if !errors.As(err, &cause) {
		t.Fatalf("原因のファイルの誤りが残らない: %v", err)
	}
	want := message.New("ロックのファイルを開けない: %v", "cannot open the lock file: %v", cause)
	if got := message.FromError(err); got != want {
		t.Fatalf("%q（期待 %q）", got, want)
	}
}

func TestAddLoopsKeepsWhatItDoesNotKnow(t *testing.T) {
	const body = `{"loops":["/a"],"repos":{"o/r":{"project":"p","approve":{"by":"me"}}},"later":[1,12345678901234567890,"<&>"],"none":null}`
	path := userConfigAt(t, body)
	before := decoded(t, path)
	if err := AddLoops("/b"); err != nil {
		t.Fatal(err)
	}
	after := decoded(t, path)
	before["loops"] = []any{"/a", "/b"}
	if !reflect.DeepEqual(after, before) {
		t.Fatalf("中身が変わった: %v（%v のはず）", after, before)
	}
}

func TestAddLoopsKeepsTheFoldersUnderAnotherCase(t *testing.T) {
	for before, want := range map[string][]string{
		`{"Loops":["/a"],"later":1}`:      {"/a", "/z"},
		`{"Loops":["/a"],"loops":["/b"]}`: {"/b", "/z"},
	} {
		path := userConfigAt(t, before)
		if err := AddLoops("/z"); err != nil {
			t.Fatal(err)
		}
		if user, err := readUserConfig(); err != nil || !slices.Equal(user.Loops, want) {
			t.Errorf("%s: 読めるフォルダ %v %v", before, user.Loops, err)
		}
		if got := decoded(t, path); len(got) != 2 {
			t.Errorf("%s: 欄が増えた %v", before, got)
		}
	}
}

func TestAddLoopsNeverRewritesWhatItCannotRead(t *testing.T) {
	for _, body := range []string{`{"loops":["/a"]`, `[]`, `{"loops":"/a"}`, `{"loops":[1]}`, `x`} {
		path := userConfigAt(t, body)
		if err := AddLoops("/b"); err == nil {
			t.Errorf("%s: 誤りを返さない", body)
		}
		if raw, err := os.ReadFile(path); err != nil || string(raw) != body {
			t.Errorf("%s: 中身が変わった %s %v", body, raw, err)
		}
	}
}

func TestAddLoopsWritesThroughALink(t *testing.T) {
	path := userConfigAt(t, "")
	kept := filepath.Join(t.TempDir(), "kept.json")
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(kept, []byte(`null`), 0o600), os.Symlink(kept, path)); err != nil {
		t.Fatal(err)
	}
	if err := AddLoops("/a"); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("リンクが普通のファイルになった: %v %v", info, err)
	}
	if got := decoded(t, kept)["loops"]; !reflect.DeepEqual(got, []any{"/a"}) {
		t.Fatalf("指していた先: %v", got)
	}
	if err := os.Remove(kept); err != nil {
		t.Fatal(err)
	}
	if err := AddLoops("/b"); err == nil {
		t.Fatal("リンクの先が無いのに書いた")
	}
	if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("先の無いリンクが普通のファイルになった: %v %v", info, err)
	}
}

func TestAddLoopsAtTheSameTimeKeepsEveryFolder(t *testing.T) {
	userConfigAt(t, "")
	const writers = 16
	var all errgroup.Group
	all.SetLimit(writers)
	want := make([]string, 0, writers)
	for i := range make([]struct{}, writers) {
		dir := "/loops/" + strconv.Itoa(i)
		want = append(want, dir)
		all.Go(func() error { return AddLoops(dir) })
	}
	if err := all.Wait(); err != nil {
		t.Fatal(err)
	}
	user, err := readUserConfig()
	slices.Sort(user.Loops)
	slices.Sort(want)
	if err != nil || !slices.Equal(user.Loops, want) {
		t.Fatalf("足したフォルダ: %v %v", user.Loops, err)
	}
}

func TestTheVoiceSettingsAreReadWithoutBreakingTheOtherSettings(t *testing.T) {
	userConfigAt(t, `{"voiceEngine":["/x/engine","--port","1"],"filmBrowser":"/x/shell"}`)
	if words, err := VoiceEngine(); err != nil || !slices.Equal(words, []string{"/x/engine", "--port", "1"}) || FilmBrowser() != "/x/shell" {
		t.Fatal(words, err, FilmBrowser())
	}
	userConfigAt(t, `{"voiceEngine":"rm -rf x","filmBrowser":1,"repos":{"o/r":{"approve":"optional"}}}`)
	if words, err := VoiceEngine(); err == nil || words != nil || FilmBrowser() != "" || ApproveNeeded("o/r") {
		t.Fatal(words, err, FilmBrowser())
	}
	userConfigAt(t, "")
	if words, err := VoiceEngine(); err != nil || words != nil {
		t.Fatal(words, err)
	}
}
