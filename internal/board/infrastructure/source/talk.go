//declscope:core

package source

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/agent"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
)

const (
	whyLimit = 300
	// WHY: StructuredOutput は返事の形を返す内部の道具。並べないと、絞り込みで外れて返事が空のまま終わりうる
	talkTools = "Read,Grep,Glob,StructuredOutput"
)

//go:embed talk.md
var talkBrief string

//go:embed talk.json
var talkSchema string

type talkResult struct {
	Type    string           `json:"type"`
	Result  string           `json:"result"`
	IsError bool             `json:"is_error"`
	Said    *json.RawMessage `json:"structured_output"`
}

// WHY: --tools と --mcp-config は2つ書くと足し合わさる。起動の文にもあると、書く道具や外の道具まで渡る
func opensTalk(s settings.Settings) bool {
	words := strings.Fields(s.Agent)
	return s.TakesModel(s.Agent) && !agent.HasFlag(words, "--tools") && !agent.HasFlag(words, "--mcp-config")
}

// WHY: エンジンの agent は使い回さない。組ごと止めず structured_output も読まないので、孫が残り返事が取れない
func (s *Source) Talk(ctx context.Context, about []byte) ([]byte, error) {
	pinned, err := s.pinned()
	if err != nil {
		return nil, err
	}
	words := strings.Fields(pinned.Agent)
	// WHY: --mcp-config・--tools・--add-dir は続く字も値に読むので、すぐ後ろは別の旗か終わりにする
	args := append(words[1:len(words):len(words)], "--output-format", settings.StreamFormat, "--verbose",
		"--permission-mode", "dontAsk", "--no-session-persistence", "--tools", talkTools,
		"--mcp-config", `{"mcpServers":{}}`, "--strict-mcp-config", "--json-schema", talkSchema, "--add-dir", s.Loop)
	if model := pinned.Roles["requirement-analyst"]; model != "" && !agent.HasFlag(words[1:], "--model") {
		args = append(args, "--model", model)
	}
	cmd := bounded.GroupCommand(ctx, words[0], args...)
	cmd.Dir, cmd.Env = pinned.Project, append(os.Environ(), "LOOP_STEP_AGENT=1")
	cmd.Stdin = strings.NewReader(talkBrief + string(about) + "\n")
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	runErr := cmd.Run()
	return talkEnd(out.Bytes(), errOut.String(), runErr)
}

// WHY: 会話と同じ見分けで選ぶ。2つ目の値は、エージェントに書かせないプロジェクトの場所
func FilmAgent(config string) (words []string, project string, err error) {
	given, err := settings.Read(config)
	if err != nil {
		return nil, "", message.Errorf("ループの設定を読めない: %w", "Cannot read the loop settings: %w", err)
	}
	pinned, err := (&Source{Loop: given.Loop}).pinned()
	if err != nil {
		return nil, "", err
	}
	if !opensTalk(pinned) {
		return nil, "", message.Errorf("このループの起動の文は claude でないか、道具の指定を持つので、動画は頼めない",
			"Cannot make a video: this loop's agent command is not claude, or it already sets its tools")
	}
	return strings.Fields(pinned.Agent), pinned.Project, nil
}

func talkEnd(stdout []byte, stderr string, runErr error) ([]byte, error) {
	var last talkResult
	for _, l := range bytes.Split(stdout, []byte("\n")) {
		var line talkResult
		if json.Unmarshal(l, &line) == nil && line.Type == "result" {
			last = line
		}
	}
	if runErr == nil && !last.IsError && last.Said != nil {
		return *last.Said, nil
	}
	// WHY: 知らせは頭から切るので claude の字を先に置く。長い標準エラーの後ろだと消える
	return nil, talkError{errors.Join(errors.New(last.Result), errors.New(stderr), runErr)}
}

type talkError struct{ all error }

func (e talkError) Error() string {
	why := []rune(strings.TrimSpace(e.all.Error()))
	return string(why[:min(len(why), whyLimit)])
}
