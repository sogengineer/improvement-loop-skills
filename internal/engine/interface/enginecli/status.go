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
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/worktree"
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
	f, config := flags("status", stderr)
	asJSON := f.Bool("json", false, "JSON で出す")
	if f.Parse(args) != nil || *config == "" {
		say(stderr, "使い方: loopctl status --config <config.yaml> [--json]")
		return exitUsage
	}
	s, store, err := open(*config)
	if err != nil {
		return fail(stderr, err)
	}
	entries, err := store.reader.Entries()
	if err != nil {
		return fail(stderr, err)
	}
	if len(entries) == 0 && !*asJSON {
		say(stdout, "まだ始めていないループ\t→ loopctl runner --config "+*config)
		return exitOK
	}
	head, _ := worktree.NewMainline(s.Project, s.MainBranch, gitLimit).Head() // WHY: 読めなければ空で、マージ後の取り込みのレーンを出さないだけ
	view := statusOf(entries, head, oslock.Held(oslock.RunnerLock(s.Loop)))
	if *asJSON {
		raw, err := json.MarshalIndent(view, "", "  ")
		if err != nil {
			return fail(stderr, err)
		}
		say(stdout, string(raw))
		return exitOK
	}
	say(stdout, fmt.Sprintf("止めた: %v・ループ全体のエスカレーション: %s", view.Halted, orDash(view.Stall)))
	if engine.Finished(entries) {
		say(stdout, "このループは終わった")
	} else if !view.Running {
		say(stdout, "ランナーが動いていない")
	}
	say(stdout, fmt.Sprintf("あなたの対応待ち: %d 件", len(view.YourTurn)))
	for _, t := range view.YourTurn {
		say(stdout, "- "+yourTurnLine(t, *config))
	}
	for _, l := range view.Lanes {
		say(stdout, fmt.Sprintf("%s\t%s\t%s\t%s", l.Lane, l.State, l.Progress, orDash(l.Next)))
	}
	return exitOK
}

func yourTurnLine(t engine.YourTurn, config string) string {
	switch {
	case t.Question:
		return fmt.Sprintf("%s\t%s\t→ loopctl answer --config %s --lane %s --question <問い> --choice <選択肢>", t.Lane, t.Text, config, t.Lane)
	case t.Lane == "":
		return fmt.Sprintf("ループ全体\t%s\t→ loopctl runner resume --config %s", t.Text, config)
	}
	return fmt.Sprintf("%s\t%s\t→ loopctl runner instruct --config %s --lane %s retry（もう一度）か abandon（やめる）", t.Lane, t.Text, config, t.Lane)
}

func statusOf(entries []domain.Entry, main string, running bool) statusView {
	rec, _ := domain.FoldRecord(entries)
	lanes := func(name string) (bool, bool) {
		l := rec.Lane(name)
		return l.State() == domain.Pending && !l.Open(), l.State() == domain.Escalated
	}
	view := statusView{Halted: rec.Halted(), Stall: string(rec.Stall()), Running: running, YourTurn: engine.YourTurns(entries, running), Lanes: []statusLane{}}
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

func budgetLines(project string) []string {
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
	return append([]string{fmt.Sprintf("%d 行のうち超えた行 %d", len(results), over)}, lines...)
}
