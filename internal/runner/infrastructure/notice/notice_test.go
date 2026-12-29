//go:build unix

package notice

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
)

func TestNoticePassesTheTurnOnlyByEnvironmentAndStdin(t *testing.T) {
	dir := t.TempDir()
	out, bomb := filepath.Join(dir, "out"), filepath.Join(dir, "bomb")
	script := filepath.Join(dir, "notify.sh")
	body := "#!/bin/sh\n{ printf '%s|' \"$@\"; echo; echo \"$LOOP_TURN_KIND $LOOP_TURN_LANE $LOOP_TURN_LOOP\"; echo \"$LOOP_TURN_TEXT\"; cat; } > " + out + "\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	text := "問い q「$(touch " + bomb + ")」選択肢 a"
	if err := New([]string{script, "-title", "{title}", "-message", "{message}", "-open", "{url}"}, "loop-a", message.Japanese).Notify(application.Turn{Lane: "r1/x", Question: true, Text: text}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	want := "-title|改善ループ|-message|あなたの対応待ち（問い）・loop-a|-open||\nquestion r1/x loop-a\n" + text + "\n" + text + "\n"
	if string(raw) != want {
		t.Fatalf("渡した中身が違う:\n%s\n期待:\n%s", raw, want)
	}
	if _, err := os.Stat(bomb); err == nil {
		t.Fatal("問いの文がコマンドとして実行された")
	}
}

func TestNoticeIsSilentWithoutACommandAndReportsAFailedOne(t *testing.T) {
	if err := New(nil, "loop", message.Japanese).Notify(application.Turn{Text: "x"}); err != nil {
		t.Fatalf("コマンドが無いのに誤り: %v", err)
	}
	if err := New([]string{"sh", "-c", "exit 3"}, "loop", message.Japanese).Notify(application.Turn{Text: "x"}); err == nil {
		t.Fatal("落ちたコマンドを出せたとした")
	}
	if err := New([]string{filepath.Join(t.TempDir(), "none")}, "loop", message.Japanese).Notify(application.Turn{Text: "x"}); err == nil {
		t.Fatal("無いコマンドを出せたとした")
	}
}

func TestAnEnglishNoticeHasNoJapanese(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	words := []string{"sh", "-c", `printf '%s|' "$@" > "$0"`, out, "{title}", "{message}"}
	if err := New(words, "loop-a", message.English).Notify(application.Turn{Lane: "r1/x", Text: "x"}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if want := "Improvement loop|Your turn (escalation): loop-a|"; string(raw) != want {
		t.Fatalf("渡した中身が違う: %q（期待 %q）", raw, want)
	}
}
