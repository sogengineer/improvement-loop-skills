//declscope:core

package enginecli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
)

func TestStatusListsYourTurnUntilTheHumanActs(t *testing.T) {
	config, loop := writeConfig(t)
	if code, _, errOut := call(t, start, "--config", config); code != exitOK {
		t.Fatal(errOut)
	}
	store := recordfile.NewRecordFile(settings.Record(loop), func() domain.Instant { return 5 }, nil)
	question := `{"questions":[{"id":"db","kind":"","title":"DB の形を変えてよいか","premise":"","choices":[{"id":"go","label":"","effect":""},{"id":"stop","label":"","effect":""}],"recommended":"go","why":""}]}`
	askStamp, escStamp := domain.NewStamp(10, 1, "r1", 1), domain.NewStamp(11, 1, "r1/a", 0)
	run := domain.NewRun(domain.StepIntake, domain.NewTarget("", ""), 1)
	asked, err := domain.NewJudgedEntry(askStamp, run, domain.GateAsk, false, question)
	if err != nil {
		t.Fatal(err)
	}
	design := domain.NewRun(domain.StepDesign, domain.NewTarget("a", ""), 1)
	entries := []domain.Entry{domain.NewIssuedEntry(askStamp, run, 100), asked.WithUsage(domain.NewMissingUsage("x")),
		domain.NewIssuedEntry(domain.NewStamp(11, 1, "r1/a", 1), design, 100),
		domain.NewReapedEntry(domain.NewStamp(11, 1, "r1/a", 1), design, domain.NoReply, false).WithUsage(domain.NewMissingUsage("x")),
		domain.NewEscalatedEntry(escStamp, domain.LimitReached, domain.NoReply, 0).WithNote("試行の上限"),
		domain.NewEscalatedEntry(domain.NewStamp(12, 0, "", 0), domain.RunTimeLimit, "", 0).WithNote("長すぎる")}
	for _, e := range entries {
		if _, err := store.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	code, out, errOut := call(t, status, "--config", config)
	for _, want := range []string{"あなたの対応待ち: 3 件", "問い db「DB の形を変えてよいか」選択肢 go・stop", "loopctl answer --config " + config + " --lane r1 ",
		"r1/a\tエスカレーション limit_reached: 試行の上限", "loopctl runner instruct --config " + config + " --lane r1/a", "ループ全体\tエスカレーション run_time_limit: 長すぎる\t→ loopctl runner resume --config " + config} {
		if code != exitOK || !strings.Contains(out, want) {
			t.Fatalf("状態に %q が無い: %d %s %s", want, code, out, errOut)
		}
	}
	if code, _, errOut := call(t, answer, "--config", config, "--lane", "r1", "--question", "db", "--choice", "go"); code != exitOK {
		t.Fatal(errOut)
	}
	_, out, _ = call(t, status, "--config", config, "--json")
	var view statusView
	if json.Unmarshal([]byte(out), &view) != nil || len(view.YourTurn) != 2 || view.YourTurn[0].Lane != "r1/a" || view.YourTurn[1].Lane != "" {
		t.Fatalf("答えた問いが人の番に残る・ほかが消えた: %s", out)
	}
}

func TestStatusCountsTheWholeLoopOnceWhenItAwaitsAResume(t *testing.T) {
	whole := domain.NewStamp(2, 0, "", 0)
	halt := domain.NewInstructionEntry(whole, domain.Halt)
	stall := domain.NewEscalatedEntry(whole, domain.RestartBurst, "", 0)
	for _, c := range []struct {
		name    string
		held    bool
		entries []domain.Entry
		text    string
	}{
		{"動いている", true, nil, ""},
		{"起こしていない", false, nil, "ランナーが動いていない（落ちたか、まだ起こしていない）"},
		{"止めた", false, []domain.Entry{halt}, "人が止めて、ランナーが終わった"},
		{"止めているがまだ居る", true, []domain.Entry{halt}, ""},
		{"ループ全体のエスカレーション", true, []domain.Entry{stall}, "エスカレーション restart_burst"},
		{"エスカレーションの後に止めているがまだ居る", true, []domain.Entry{stall, halt}, ""},
		{"エスカレーションの後に落ちた", false, []domain.Entry{stall}, "エスカレーション restart_burst"},
		{"寄せた行の後のエスカレーション", true, []domain.Entry{stall, domain.NewEscalatedEntry(whole, domain.UnreadableLines, "", 1)}, "エスカレーション restart_burst"},
		{"追うのをやめて終わった", false, []domain.Entry{domain.NewEscalatedEntry(whole, domain.RunTimeLimit, "", 0).WithNote(engine.FollowEndNote)}, ""},
	} {
		view := statusOf(append([]domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "digest", 1)}, c.entries...), "", c.held, message.Japanese)
		if c.text == "" && len(view.YourTurn) != 0 || c.text != "" && (len(view.YourTurn) != 1 || view.YourTurn[0] != engine.YourTurn{Text: c.text}) {
			t.Errorf("%s: %+v（%q のはず）", c.name, view.YourTurn, c.text)
		}
	}
}

func TestStatusNeverSuggestsResumingAFinishedLoop(t *testing.T) {
	config, loop := writeConfig(t)
	if code, _, errOut := call(t, start, "--config", config); code != exitOK {
		t.Fatal(errOut)
	}
	shown := func(want string, resume bool) {
		t.Helper()
		if _, out, _ := call(t, status, "--config", config); !strings.Contains(out, want) || strings.Contains(out, "loopctl runner") != resume {
			t.Fatalf("%q が無いか、再開の勧めが違う（%v のはず）: %s", want, resume, out)
		}
	}
	shown("あなたの対応待ち: 1 件\n- ループ全体\t", true)
	store := recordfile.NewRecordFile(settings.Record(loop), func() domain.Instant { return 5 }, nil)
	if _, err := store.Append(domain.NewEscalatedEntry(domain.NewStamp(12, 0, "", 0), domain.RunTimeLimit, "", 0).WithNote(engine.FollowEndNote)); err != nil {
		t.Fatal(err)
	}
	shown("このループは終わった\nあなたの対応待ち: 0 件\n", false)
}
