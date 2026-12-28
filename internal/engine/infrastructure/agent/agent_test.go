//declscope:core

package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
)

func fake(t *testing.T, body string) []string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "agent.sh")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return []string{p}
}

func TestReplyAndUsageComeFromTheLastResultLine(t *testing.T) {
	a := NewAgent(fake(t, `cat >/dev/null
echo 'working...'
echo '{"type":"result","result":"こたえ","is_error":false,"usage":{"input_tokens":5,"output_tokens":7,"cache_read_input_tokens":2,"cache_creation_input_tokens":1}}'`), os.Environ())
	reply, usage, err := a.Run(context.Background(), "m", "", t.TempDir(), "依頼")
	if err != nil || reply != "こたえ" || usage.Input() != 5 || usage.Output() != 7 || usage.Cache() != 3 {
		t.Fatalf("%q %+v %v", reply, usage, err)
	}
}

func TestThePromptReachesTheAgentOnStandardInputAndTheModelIsPassed(t *testing.T) {
	a := NewAgent(fake(t, `echo "$@ $(cat)"`), os.Environ())
	reply, usage, err := a.Run(context.Background(), "opus", "", t.TempDir(), "依頼文")
	if err != nil || reply != "--model opus 依頼文" || usage.Missing() == "" {
		t.Fatalf("%q %+v %v", reply, usage, err)
	}
}

// WHY: claude 互換でないコマンド（codex ほか）には役割のモデルを足さない。足すと codex が知らないモデルの名で落ちる
func TestAPlainAgentGetsNoModel(t *testing.T) {
	a := NewPlainAgent(fake(t, `echo "$@ $(cat)"`), os.Environ())
	reply, _, err := a.Run(context.Background(), "fable", "", t.TempDir(), "依頼文")
	if err != nil || reply != "依頼文" {
		t.Fatalf("%q %v", reply, err)
	}
}

func TestFailuresMapToTheTypedErrors(t *testing.T) {
	cases := map[string]struct {
		body string
		want any
	}{
		"usage":    {`echo '{"type":"result","is_error":true,"result":"Claude usage limit reached. resets 2026-12-20T05:00:00Z"}'`, new(*wrap.UsageLimitError)},
		"provider": {`echo '{"type":"result","is_error":true,"result":"API overloaded"}'`, new(*wrap.ProviderDownError)},
		"denied":   {`echo '{"type":"result","is_error":false,"result":"","permission_denials":[{"tool_name":"Bash"}]}'`, new(*wrap.DeniedError)},
	}
	for name, c := range cases {
		a := NewAgent(fake(t, c.body), os.Environ())
		_, _, err := a.Run(context.Background(), "", "", t.TempDir(), "x")
		var ok bool
		switch want := c.want.(type) {
		case **wrap.UsageLimitError:
			ok = errors.As(err, want) && (*want).WakeAt == "2026-12-20T05:00:00Z"
		case **wrap.ProviderDownError:
			ok = errors.As(err, want)
		case **wrap.DeniedError:
			ok = errors.As(err, want) && (*want).Operations[0] == "Bash"
		}
		if !ok {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestAnUnknownFailureIsAPlainError(t *testing.T) {
	a := NewAgent(fake(t, `echo oops >&2; exit 4`), os.Environ())
	_, _, err := a.Run(context.Background(), "", "", t.TempDir(), "x")
	var limit *wrap.UsageLimitError
	if err == nil || errors.As(err, &limit) {
		t.Fatalf("誤り %v", err)
	}
}
