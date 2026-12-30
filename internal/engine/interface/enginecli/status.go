//declscope:core

package enginecli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/devtools/budget"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/worktree"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/interface/terminal"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
)

const budgetTable = "internal/devtools/budget/budget.json"

type statusLane struct {
	Lane     string `json:"lane"`
	Progress string `json:"progress"`
	Next     string `json:"next,omitempty"`
	Attempt  int    `json:"attempt,omitempty"`
	State    string `json:"state"`
}

// WHY: 落ちて起こし直されないランナーは記録では動いて見えるので、ロックを持つかも出す
type statusView struct {
	Halted   bool              `json:"halted"`
	Stall    string            `json:"stall"`
	Running  bool              `json:"runner_running"`
	YourTurn []engine.YourTurn `json:"your_turn"`
	Lanes    []statusLane      `json:"lanes"`
}

func Status(args []string, stdout, stderr io.Writer) int {
	f, config := flags("status", stderr, map[string]message.Text{"json": message.New("JSON で出す", "print as JSON")})
	asJSON := f.Bool("json", false, "")
	if f.Parse(args) != nil || *config == "" {
		return misused(stderr, message.New("使い方: loopctl status --config <config.yaml> [--json]",
			"Usage: loopctl status --config <config.yaml> [--json]"))
	}
	s, store, err := open(*config)
	if err != nil {
		return unread(stderr, err)
	}
	return showStatus(s, store, *config, *asJSON, stdout, stderr)
}

func showStatus(s settings.Settings, store recordStore, config string, asJSON bool, stdout, stderr io.Writer) int {
	language := Spoken(s)
	term := terminal.New(stdout, stderr, language)
	entries, err := store.reader.Entries()
	if err != nil {
		return fail(term, err)
	}
	if len(entries) == 0 && !asJSON {
		term.Say(message.New("まだ始めていないループ\t→ loopctl runner --config %s",
			"The loop has not started yet\t→ loopctl runner --config %s", config))
		return exitOK
	}
	head, _ := worktree.NewMainline(s.Project, s.MainBranch, gitLimit).Head() // WHY: 読めなければ空で、マージ後の取り込みのレーンを出さないだけ
	view := statusOf(entries, head, oslock.Held(oslock.RunnerLock(s.Loop)), language)
	if asJSON {
		raw, err := json.MarshalIndent(view, "", "  ")
		if err != nil {
			return fail(term, err)
		}
		say(stdout, string(raw))
		return exitOK
	}
	term.Say(message.New("止めた: %v・ループ全体のエスカレーション: %s", "Halted: %v; whole-loop escalation: %s", view.Halted, orDash(view.Stall)))
	if engine.Finished(entries) {
		term.Say(message.New("このループは終わった", "This loop has finished"))
	} else if !view.Running {
		term.Say(message.New("ランナーが動いていない", "The runner is not running"))
	}
	term.Say(message.New("あなたの対応待ち: %d 件", "Your turn: %d", len(view.YourTurn)))
	for _, t := range view.YourTurn {
		term.Say(message.New("- %s", "- %s", yourTurnLine(t, config)))
	}
	for _, l := range view.Lanes {
		say(stdout, fmt.Sprintf("%s\t%s\t%s\t%s", l.Lane, l.State, l.Progress, orDash(l.Next)))
	}
	return exitOK
}

func yourTurnLine(t engine.YourTurn, config string) message.Text {
	switch {
	case t.Question:
		return message.New("%s\t%s\t→ loopctl answer --config %s --lane %s --question <問い> --choice <選択肢>",
			"%s\t%s\t→ loopctl answer --config %s --lane %s --question <question> --choice <choice>", t.Lane, t.Text, config, t.Lane)
	case t.Lane == "":
		return message.New("ループ全体\t%s\t→ loopctl runner resume --config %s", "Whole loop\t%s\t→ loopctl runner resume --config %s", t.Text, config)
	}
	return message.New("%s\t%s\t→ loopctl runner instruct --config %s --lane %s retry（もう一度）か abandon（やめる）",
		"%s\t%s\t→ loopctl runner instruct --config %s --lane %s retry (try again) or abandon (give up)", t.Lane, t.Text, config, t.Lane)
}

func statusOf(entries []domain.Entry, main string, running bool, language message.Language) statusView {
	rec, _ := domain.FoldRecord(entries)
	lanes := func(name string) (bool, bool) {
		l := rec.Lane(name)
		return l.State() == domain.Pending && !l.Open(), l.State() == domain.Escalated
	}
	view := statusView{Halted: rec.Halted(), Stall: string(rec.Stall()), Running: running, YourTurn: engine.YourTurnsIn(entries, running, language), Lanes: []statusLane{}}
	for _, s := range step.Survey(progress.FoldWith(entries, engine.Readings).WithMain(main), lanes) {
		l := statusLane{Lane: s.Lane(), Progress: string(s.State()), State: string(rec.Lane(s.Lane()).State())}
		if s.State() == step.StateReady {
			l.Next, l.Attempt = string(s.Start().Run().Step()), s.Start().Run().Attempt()
		}
		view.Lanes = append(view.Lanes, l)
	}
	return view
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func budgetLines(project string, l message.Language) []string {
	fsys := os.DirFS(project)
	tb, err := budget.ReadTable(fsys, budgetTable)
	if err != nil {
		return nil
	}
	results, err := budget.Measure(budget.Env{FS: fsys, Table: budgetTable, Today: time.UnixMilli(int64(clock.Now())).UTC()}, tb, false)
	if err != nil {
		return nil
	}
	over := 0
	var lines []string
	for _, r := range results {
		if r.Exceeded {
			over++
			lines = append(lines, fmt.Sprintf("%s %d/%d", r.ID, r.Value, r.Limit))
		}
	}
	total := message.New("%d 行のうち超えた行 %d", "rows: %d, over the limit: %d", len(results), over).In(l)
	return append([]string{total}, lines...)
}
