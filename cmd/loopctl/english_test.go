//declscope:core

package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
	runnerdomain "github.com/sogengineer/improvement-loop-skills/internal/runner/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/notice"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/occupancy"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/preflight"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/process"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/runlog"
)

var englishJapanese = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}、。「」（）・｜]`)

type englishLoop struct {
	config string
	dir    string
}

func englishConfig(t *testing.T, language string) englishLoop {
	t.Helper()
	dir := t.TempDir()
	// WHY: 本物のホームのままだと、ランナーが版の実行ファイルや登録先を手元に書く
	t.Setenv("HOME", filepath.Join(dir, "home"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	// WHY: 登録の plist は今の PATH を写すので、手元の場所が出力に入る
	t.Setenv("PATH", "/usr/bin:/bin")
	l := englishLoop{config: filepath.Join(dir, "config.yaml"), dir: filepath.Join(dir, "reports", "harness")}
	englishWrite(t, l, language)
	return l
}

func englishWrite(t *testing.T, l englishLoop, language string) {
	t.Helper()
	dir := filepath.Dir(l.config)
	// WHY: 無いと、範囲の外の日本語だけの誤り（検査の決め方が無い）で通しが止まる
	body := "check-command: \"true\"\nreports-dir: " + filepath.Join(dir, "reports") + "\nproject-dir: " + filepath.Join(dir, "proj") +
		"\nworktrees-dir: " + filepath.Join(dir, "wt") + "\nrounds: 2\nthemes-per-round: 1\nlanguage: " + language + "\n"
	if err := os.WriteFile(l.config, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func englishCall(args ...string) (int, string) {
	var out, errOut bytes.Buffer
	code := commands()[args[0]](args[1:], nil, &out, &errOut)
	return code, out.String() + errOut.String()
}

func englishExpect(t *testing.T, code int, want string, args ...string) {
	t.Helper()
	got, out := englishCall(args...)
	t.Logf("$ loopctl %s\n%s", strings.Join(args, " "), out)
	if got != code || !strings.Contains(out, want) || englishJapanese.MatchString(out) {
		t.Errorf("%v: 終了コード %d（期待 %d）、%q を含む英語の文でない: %s", args, got, code, want, out)
	}
}

func englishAppend(t *testing.T, l englishLoop, entries ...domain.Entry) {
	t.Helper()
	store := recordfile.NewRecordFile(settings.Record(l.dir), func() domain.Instant { return 5 }, nil)
	for _, e := range entries {
		if _, err := store.Append(e); err != nil {
			t.Fatal(err)
		}
	}
}

func englishJudged(t *testing.T, lane string, step domain.StepID, target string, gate domain.GateDecision, payload string) []domain.Entry {
	t.Helper()
	stamp, run := domain.NewStamp(10, 1, lane, 1), domain.NewRun(step, domain.NewTarget(target, ""), 1)
	judged, err := domain.NewJudgedEntry(stamp, run, gate, false, payload)
	if err != nil {
		t.Fatal(err)
	}
	return []domain.Entry{domain.NewIssuedEntry(stamp, run, 100), judged.WithUsage(domain.NewMissingUsage("x"))}
}

func TestAnEnglishLoopPrintsNoJapaneseFromStartToFinish(t *testing.T) {
	// WHY: 機械の言語を日本語に固定しないと、写しの言語でなく機械の言語で出ても通る
	t.Setenv("LC_ALL", "ja_JP.UTF-8")
	l := englishConfig(t, "en")
	englishExpect(t, 0, "Started the loop", "start", "--config", l.config)
	englishWrite(t, l, "ja")
	if g, ok, err := runnerChooseEngine(l.config); err != nil || !ok || g.Language != message.English {
		t.Fatalf("ランナーに写しの言語が渡らない: %q %v %v", g.Language, ok, err)
	}
	englishAppend(t, l, englishJudged(t, "r1", domain.StepIntake, "", domain.GatePass,
		`{"intake":{"requests":[{"id":"q1","source":"human","verdict":"adopt","theme":"t"}]}}`)...)
	englishAppend(t, l, englishJudged(t, "r1/t", domain.StepDesign, "t", domain.GateAsk, "{}")...)
	englishExpect(t, 0, "Your turn", "status", "--config", l.config)
	englishExpect(t, 0, "Recorded the steering", "steer", "--config", l.config, "--lane", "r1/t", "--text", "keep it small")
	englishExpect(t, 0, "Recorded the answer", "answer", "--config", l.config, "--lane", "r1/t", "--question", "q", "--choice", "a")
	englishExpect(t, 0, "## Figures for round 1", "metrics", "--config", l.config)
	englishExpect(t, 0, "", "runner", "instruct", "--config", l.config, "halt")
	englishAppend(t, l, domain.NewEscalatedEntry(domain.NewStamp(20, 1, "", 0), domain.RunTimeLimit, "", 0).WithNote(engine.FollowEndNote))
	englishExpect(t, 0, `"stall_note": "`+engine.NoteIn(engine.FollowEndNote, message.English)[:10], "runner", "status", "--config", l.config)
	englishExpect(t, 1, "A finished loop is not resumed", "runner", "resume", "--config", l.config)
	englishExpect(t, 0, "<plist", "runner", "service", "plist", "--config", l.config)
}

func TestARunningEnglishLoopWritesLogsAndNotifiesWithoutJapanese(t *testing.T) {
	t.Setenv("LC_ALL", "ja_JP.UTF-8")
	l := englishConfig(t, "en")
	englishExpect(t, 0, "Started the loop", "start", "--config", l.config)
	englishWrite(t, l, "ja")
	g, ok, err := runnerChooseEngine(l.config)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var lines bytes.Buffer
	now, dir := clock.NewClock(), t.TempDir()
	sent := filepath.Join(dir, "sent")
	// WHY: PATH に gh を置かないので、事前点検の空打ちは外のサービスに届かずに断られる
	facts := preflight.Facts{ProjectDir: g.Project, WorktreesDir: g.Worktrees, PushBranch: "loop-preflight"}
	r := application.NewRunner(application.RunnerPorts{
		Record: recordfile.NewRecordFile(settings.Record(l.dir), now.Now, nil), Engine: g.Engine, Language: g.Language,
		Processes: process.NewProcesses(dir, self, os.Environ(), now, g.Language), Occupancy: occupancy.NewOccupancy(),
		Clock: now, Log: runlog.NewLog(filepath.Join(dir, "runner.log"), now, &lines), Preflight: preflight.NewPreflight(facts, self, os.Environ()),
		Notice: notice.New([]string{"sh", "-c", `printf '%s\n%s\n%s\n' "$1" "$2" "$LOOP_TURN_TEXT" >> "$0"`, sent, "{title}", "{message}"}, "harness", g.Language),
	}, runnerdomain.TableLimits().WithLanguage(g.Language))
	if err := r.Start(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Round(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec, err := recordfile.NewRecordFile(settings.Record(l.dir), now.Now, nil).Load()
	if err != nil {
		t.Fatal(err)
	}
	notified, err := os.ReadFile(sent)
	if err != nil {
		t.Fatal("通知が出ていない: ", err, lines.String())
	}
	for name, text := range map[string]string{"記録": rec.StallNote(), "通知": string(notified), "出力の行": lines.String()} {
		t.Logf("%s:\n%s", name, text)
		if text == "" || englishJapanese.MatchString(text) {
			t.Errorf("%sが英語でない: %s", name, text)
		}
	}
}

func TestTheRunnerArgumentErrorsSpeakTheLanguageOfTheMachine(t *testing.T) {
	l := englishConfig(t, "en")
	t.Setenv("LC_ALL", "en_US.UTF-8")
	englishExpect(t, 2, "Usage: loopctl runner", "runner", "--config", l.config, "stauts")
	englishExpect(t, 2, "--config is required", "runner", "status")
	for _, args := range [][]string{{"runner", "status"}, {"runner", "status", "--config", l.config + ".none"}} {
		t.Setenv("LC_ALL", "ja_JP.UTF-8")
		if code, out := englishCall(args...); code == 0 || !englishJapanese.MatchString(out) {
			t.Errorf("%v: 設定を読む前の誤りが機械の言語でない（%d）: %s", args, code, out)
		}
	}
}

func TestALoopNotStartedYetSpeaksTheLanguageOfItsConfig(t *testing.T) {
	t.Setenv("LC_ALL", "ja_JP.UTF-8")
	l := englishConfig(t, "en")
	englishExpect(t, 1, "The loop has not started yet", "runner", "status", "--config", l.config)
}
