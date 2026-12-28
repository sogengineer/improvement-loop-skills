//declscope:core

package guardsettings_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/guardsettings"
)

type pythonCase struct {
	Name     string         `json:"name"`
	Raw      string         `json:"raw"`
	Existing map[string]any `json:"existing"`
	Values   map[string]any `json:"values"`
	Problems []string       `json:"problems"`
	Settings map[string]any `json:"settings"`
	Written  []string       `json:"written"`
	Unwrit   []string       `json:"unwritten"`
	Blockers []string       `json:"blockers"`
}

func readJSON(t *testing.T, path string, into any) {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(body, into); err != nil {
		t.Fatal(err)
	}
}

func text(v any) guardsettings.Text {
	if s, ok := v.(string); ok {
		return guardsettings.NewText(s)
	}
	return guardsettings.NotText(guardsettings.Shown(v))
}

var wording = strings.NewReplacer("区切り・ワイルドカード", "分ける字・ワイルドカード", "区切りの1つ", "/ で分けた1つ", "区切りやワイルドカード", "分ける字やワイルドカード")

var (
	pythonQuoted = regexp.MustCompile(`'([^']*)'`)
	pythonWord   = strings.NewReplacer("True", "true", "False", "false", "None", "null")
)

func nonNil(l []string) []string {
	out := make([]string, len(l))
	for i, line := range l {
		out[i] = pythonWord.Replace(pythonQuoted.ReplaceAllString(wording.Replace(line), `"$1"`))
	}
	return out
}

func TestShippedItemsAreTheSameAsThePluginFiles(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	var market struct {
		Name string `json:"name"`
	}
	readJSON(t, filepath.Join(root, ".claude-plugin", "marketplace.json"), &market)
	var example struct {
		Permissions struct {
			Deny []string `json:"deny"`
		} `json:"permissions"`
	}
	readJSON(t, filepath.Join(root, "plugins", guardsettings.PluginName, "hooks", "settings.example.json"), &example)
	if market.Name != guardsettings.Marketplace {
		t.Errorf("マーケットプレイスの名 %q（%q のはず）", guardsettings.Marketplace, market.Name)
	}
	if !reflect.DeepEqual(guardsettings.DenyTemplate(), example.Permissions.Deny) {
		t.Errorf("禁止の一覧\n loopctl    %q\n プラグイン %q", guardsettings.DenyTemplate(), example.Permissions.Deny)
	}
}

func TestSameInputsGiveTheSameResultsAsThePythonEngine(t *testing.T) {
	var cases []pythonCase
	readJSON(t, "testdata/python_cases.json", &cases)
	for _, c := range cases {
		if c.Raw != "" {
			continue
		}
		v := c.Values
		values := guardsettings.NewValues(text(v["repo"]), text(v["project-dir"]), text(v["worktrees-dir"]), text(v["worktree-prefix"]),
			text(v["main-branch"]), text(v["ui-paths-regex"]), text(v["ui-principles-file"]), v["auto-merge"] == true, v["discussion-issues"] == true)
		if got := nonNil(values.Problems()); !reflect.DeepEqual(got, nonNil(c.Problems)) {
			t.Errorf("%s: 断る値 %v、Python は %v", c.Name, got, c.Problems)
			continue
		}
		if len(c.Problems) > 0 {
			continue
		}
		merged := guardsettings.Merge(c.Existing, values.Wanted(guardsettings.Marketplace, guardsettings.DenyTemplate()))
		if !reflect.DeepEqual(merged.Settings(), c.Settings) {
			t.Errorf("%s: 設定\n Go     %v\n Python %v", c.Name, merged.Settings(), c.Settings)
		}
		for what, pair := range map[string][2][]string{"書いたとき": {merged.Summary(true), c.Written}, "書かないとき": {merged.Summary(false), c.Unwrit}, "入れない理由": {merged.Blockers(), c.Blockers}} {
			if !reflect.DeepEqual(nonNil(pair[0]), nonNil(pair[1])) {
				t.Errorf("%s: %s の行\n Go     %v\n Python %v", c.Name, what, pair[0], pair[1])
			}
		}
	}
}
