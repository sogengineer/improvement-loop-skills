//declscope:core

package pullwrite

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/source"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

func videoCopy(t *testing.T) string {
	t.Helper()
	from := filepath.Join(t.TempDir(), "秘密の名.mp4")
	if err := os.WriteFile(from, []byte("\x00\x00\x00\x18ftypisom rest"), 0o600); err != nil {
		t.Fatal(err)
	}
	files := NewVideoFiles()
	size, start, err := files.Inspect(from)
	if err != nil || size != 17 || string(start) != "\x00\x00\x00\x18ftypisom" {
		t.Fatal(size, start, err)
	}
	to, err := files.Copy(from, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { files.Drop(to) })
	return to
}

func TestTheCopyIsPrivateUnderAHarmlessNameAndCanBeDropped(t *testing.T) {
	to := videoCopy(t)
	for path, want := range map[string]os.FileMode{to: 0o600, filepath.Dir(to): 0o700} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != want {
			t.Fatal(path, err)
		}
	}
	if strings.Contains(to, "秘密") || filepath.Ext(to) != ".mp4" {
		t.Fatal(to)
	}
	NewVideoFiles().Drop(to)
	if _, err := os.Stat(filepath.Dir(to)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("写しが残った", err)
	}
}

func TestAFolderOrAMissingFileIsNotAVideo(t *testing.T) {
	files := NewVideoFiles()
	for _, path := range []string{t.TempDir(), filepath.Join(t.TempDir(), "none")} {
		if _, _, err := files.Inspect(path); err == nil {
			t.Error(path)
		}
	}
	if _, err := files.Copy(filepath.Join(t.TempDir(), "none"), ""); err == nil {
		t.Error("無いファイルを写した")
	}
}

func TestACopyIntoAFolderStaysInside(t *testing.T) {
	from := videoCopy(t)
	into := filepath.Join(t.TempDir(), "job", "copy")
	to, err := NewVideoFiles().Copy(from, into)
	if err != nil {
		t.Fatal(err)
	}
	if rel, err := filepath.Rel(into, to); err != nil || !filepath.IsLocal(rel) {
		t.Fatal("写しが指定の場所の外", to)
	}
}

func TestTheVideoIsHandedToGHFromItsOwnFolder(t *testing.T) {
	gh, g, _ := newFakeGH(t)
	to := videoCopy(t)
	if err := g.Attach("o/r", 7, "body", to); err != nil {
		t.Fatal(err)
	}
	if err := g.WriteBody("o/r", 7, "body"); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"GH_REPO= pr edit 7 -R o/r --body-file body.md --attach " + filepath.Base(to),
		"GH_REPO= pr edit 7 -R o/r --body-file -",
	}
	if got := gh.calls(); !slices.Equal(got, want) {
		t.Fatalf("%q", got)
	}
	if body, err := os.ReadFile(filepath.Join(filepath.Dir(to), videoBodyFile)); err != nil || string(body) != "body" {
		t.Fatal(string(body), err)
	}
}

func TestOnlyWhatGHSaidComesBackFromAFailedWrite(t *testing.T) {
	gh, g, log := newFakeGH(t)
	to := videoCopy(t)
	gh.set("fail", "HTTP 403: no permission")
	for _, err := range []error{g.Attach("o/r", 7, "b", to), g.WriteBody("o/r", 7, "b")} {
		if err == nil || fmt.Sprint(err) != "HTTP 403: no permission" {
			t.Error(err)
		}
	}
	if log.Len() == 0 {
		t.Error("ログに出ない")
	}
	gh.set("slow", "")
	if err := g.attach(100*time.Millisecond, "o/r", 7, "b", to); err == nil {
		t.Error("打ち切りが成功になった")
	}
}

func TestBadArgumentsNeverReachGHForAVideo(t *testing.T) {
	gh, g, _ := newFakeGH(t)
	to := videoCopy(t)
	for _, repo := range []string{"", "o/r --admin"} {
		if g.Attach(repo, 1, "b", to) == nil || g.WriteBody(repo, 1, "b") == nil {
			t.Error(repo)
		}
	}
	if g.Attach("o/r", 0, "b", to) == nil || g.WriteBody("o/r", -1, "b") == nil || len(gh.calls()) != 0 {
		t.Fatal(gh.calls())
	}
}

func TestAGHWithoutAttachIsTooOld(t *testing.T) {
	gh, _, _ := newFakeGH(t)
	log := &bytes.Buffer{}
	video := NewVideo(&source.GitHub{}, log, message.English)
	if video.CanAttach() {
		t.Error("旗の無い gh を使える")
	}
	gh.set("fail", "")
	if video.CanAttach() || log.Len() == 0 {
		t.Error("落ちる gh を使える")
	}
	if _, ok := video.PullBody("o/r", 1); ok {
		t.Error("読めないのに読めた")
	}
}
