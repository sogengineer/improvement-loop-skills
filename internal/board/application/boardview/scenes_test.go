//declscope:core

package boardview_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
)

func sceneMatches[T any](t *testing.T, name string) {
	t.Helper()
	raw, err := os.ReadFile("../../../../skills/improvement-loop/board/test/fixtures/" + name)
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var view T
	if err := dec.Decode(&view); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	again, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	var want, got any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(again, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("%s: 書き直すと変わる\n%s", name, again)
	}
}

func TestScenesMatchTheViewWithoutMissingOrExtraFields(t *testing.T) {
	for n := 1; n <= 7; n++ {
		sceneMatches[boardview.Board](t, fmt.Sprintf("scene%d.board.json", n))
	}
	sceneMatches[boardview.ThemeDetail](t, "returned.theme.json")
	sceneMatches[boardview.ThemeDetail](t, "asking.theme.json")
	sceneMatches[boardview.Board](t, "running-round.board.json")
	sceneMatches[boardview.Pulls](t, "open.pulls.json")
	sceneMatches[boardview.ThemePulls](t, "open.pull.json")
	sceneMatches[boardview.ThemeConflicts](t, "open.conflict.json")
}
