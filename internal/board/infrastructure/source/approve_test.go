//declscope:core

package source

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
)

func TestSetApproveKeepsEverythingElse(t *testing.T) {
	home := isolate(t, "exit 1")
	path := filepath.Join(home, "improvement-loop", "board.json")
	write(t, path, `{"loops":["/a"],"other":1,"repos":{"o/r":{"project":"p","more":true},"o/s":{"approve":"optional"},"o/n":null}}`)
	if !ApproveNeeded("o/r") || ApproveNeeded("o/s") || !ApproveNeeded("o/none") {
		t.Fatal("読み")
	}
	for _, repo := range []string{"o/r", "o/n", "o/new"} {
		if err := SetApprove(repo, "optional"); err != nil || ApproveNeeded(repo) {
			t.Fatal(repo, err)
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got, want map[string]any
	const text = `{"loops":["/a"],"other":1,"repos":{"o/r":{"project":"p","more":true,"approve":"optional"},` +
		`"o/s":{"approve":"optional"},"o/n":{"approve":"optional"},"o/new":{"approve":"optional"}}}`
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(text), &want); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%s %v", raw, err)
	}
	if err := SetApprove("o/r", "none"); err == nil {
		t.Fatal("知らない値")
	}
}

func TestSetApproveWritesTheFieldsUnderAnotherCase(t *testing.T) {
	path := userConfigAt(t, `{"Repos":{"o/r":{"Approve":"optional","project":"p"}}}`)
	if err := SetApprove("o/r", "required"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	user, err := readUserConfig()
	if err != nil || !ApproveNeeded("o/r") || user.Repos["o/r"].Project != "p" || strings.Count(strings.ToLower(string(raw)), "approve") != 1 {
		t.Fatalf("%s %v", raw, err)
	}
}

func TestApproveIsNeededUnlessItClearlySaysOptional(t *testing.T) {
	home := isolate(t, "exit 1")
	path := filepath.Join(home, "improvement-loop", "board.json")
	if !ApproveNeeded("o/r") {
		t.Fatal("ファイルが無い")
	}
	for _, body := range []string{`{"repos":{"o/r":{"approve":"Optional"}}}`, `{"repos":{"o/r":{"approve":1}}}`, `{`} {
		write(t, path, body)
		if !ApproveNeeded("o/r") {
			t.Error(body)
		}
	}
	for _, body := range []string{`{`, `{"repos":[]}`, `{"repos":{"o/r":1}}`} {
		write(t, path, body)
		err := SetApprove("o/r", "optional")
		raw, readErr := os.ReadFile(path)
		if err == nil || readErr != nil || strings.TrimSpace(string(raw)) != body {
			t.Errorf("読めない設定を上書きした: %s %v %v", raw, err, readErr)
		}
	}
}

func TestFreshReplacesTheKeptPullAndDropsTheDetail(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.say(openNode("1"))
	g := &GitHub{}
	g.Pulls("owner/name", []int{1})
	g.repo("owner/name").details.keep(1, boardview.PullDetail{})
	gh.say(node("1", "MERGED", "UNKNOWN", "null", ""))
	got, ok := g.Fresh("owner/name", 1)
	if !ok || got.State != "merged" || got.Base != "main" {
		t.Fatalf("%v %+v", ok, got)
	}
	list, ok := g.Pulls("owner/name", []int{1})
	if !ok || list[0].State != "merged" || len(gh.asked()) != 2 {
		t.Fatalf("一覧の控え: %+v %d", list, len(gh.asked()))
	}
	if _, kept := g.repo("owner/name").details[1]; kept {
		t.Fatal("詳しい口の控えが残った")
	}
	for _, broken := range []string{"not json", `{"data":{"repository":{"p1":null}}}`} {
		write(t, gh.answer, broken)
		if _, ok := g.Fresh("owner/name", 1); ok {
			t.Fatal(broken)
		}
	}
	if list, ok := g.Pulls("owner/name", []int{1}); !ok || list[0].State != "merged" {
		t.Fatalf("控えが変わった: %+v", list)
	}
}
