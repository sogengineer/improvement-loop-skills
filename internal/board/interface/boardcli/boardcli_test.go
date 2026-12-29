//declscope:core

package boardcli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
)

func TestUsageIsSpokenInTheLanguageOfTheTerminal(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for locale, head := range map[string]string{"ja_JP.UTF-8": "使い方: loopctl board", "en_US.UTF-8": "Usage: loopctl board"} {
		t.Setenv("LC_ALL", locale)
		var out, log bytes.Buffer
		if code := Main([]string{"--print"}, nil, &out, &log); code != exitUsage || !strings.HasPrefix(log.String(), head) {
			t.Errorf("%s: %d %q", locale, code, log.String())
		}
	}
}

func TestPrintShowsEveryLoopAndFailsWhenNoneIsReadable(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	run := func(code int, args ...string) []byte {
		t.Helper()
		var out, log bytes.Buffer
		if got := Main(args, nil, &out, &log); got != code {
			t.Fatalf("%v: 終了コード %d（%d のはず） %s", args, got, code, log.String())
		}
		return out.Bytes()
	}
	run(exitUsage, "--print")
	run(exitError, "--print", "--loops", filepath.Join(root, "none"))
	run(exitError, "--print", "--loops", root)
	config := filepath.Join(root, "a", "config.yaml")
	body := []byte("reports-dir: " + filepath.Join(root, "a") + "\nproject-dir: " + filepath.Join(root, "p") + "\n")
	harness := filepath.Join(root, "a", "harness")
	if err := errors.Join(os.MkdirAll(harness, 0o700), os.WriteFile(config, body, 0o600),
		os.WriteFile(filepath.Join(harness, "config.yaml"), body, 0o600), os.WriteFile(filepath.Join(harness, "go-runner.jsonl"), nil, 0o600),
		os.MkdirAll(filepath.Join(home, "improvement-loop"), 0o700),
		os.WriteFile(filepath.Join(home, "improvement-loop", "board.json"), []byte(`{"loops":["`+root+`"]}`), 0o600)); err != nil {
		t.Fatal(err)
	}
	var board boardview.Board
	if err := json.Unmarshal(run(exitOK, "--print"), &board); err != nil || board.Schema != 2 || len(board.Loops) != 1 || board.Loops[0].View == nil {
		t.Fatalf("版2の形: %v %+v", err, board)
	}
}
