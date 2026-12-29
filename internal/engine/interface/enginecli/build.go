//declscope:core

// WHY: ランナーの interface はエンジンの infrastructure を参照しないので、組み立てはここで行う
package enginecli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/check"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/guard"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/orderfile"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/outcomefile"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/publish"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/worktree"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/interface/terminal"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
)

const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2
)

// WHY: 並びは優先順なので、並べ替えるとステップを起こすモデルが変わる
var stepRoles = map[domain.StepID][]string{
	domain.StepIntake:    {"impact-reviewer", "requirement-analyst", "planner-implementer"},
	domain.StepDesign:    {"requirement-analyst", "planner-implementer"},
	domain.StepImplement: {"implementer", "planner-implementer"},
	domain.StepReview:    {"second-opinion"},
	domain.StepAccept:    {"planner-implementer"},
	domain.StepRetro:     {"planner-implementer"},
}

func models(roles map[string]string) map[domain.StepID]string {
	out := map[domain.StepID]string{}
	for id, keys := range stepRoles {
		for _, k := range keys {
			if roles[k] != "" {
				out[id] = roles[k]
				break
			}
		}
	}
	return out
}

// WHY: git や gh が返らないとエンジンの判断と PR の追いが止まるので、時間を区切る
const (
	gitLimit  = 10 * time.Second
	pullLimit = 60 * time.Second
)

const second = domain.Minute / 60

func Build(s settings.Settings) *engine.Engine {
	opts := engine.Options{Loop: s.Loop, Project: s.Project, Worktrees: s.Worktrees, Prefix: s.Prefix, AdoptCap: s.ThemesPerRound,
		Models: models(s.Roles), Fallback: s.Fallback}
	pulls := publish.NewPublisher("gh", "", s.Project, s.MainBranch, nil)
	pull := func(ctx context.Context, branch string) (string, error) {
		ctx, cancel := context.WithTimeout(ctx, pullLimit)
		defer cancel()
		_, state, _, err := pulls.Pull(ctx, branch)
		return state, err
	}
	line := worktree.NewMainline(s.Project, s.MainBranch, gitLimit)
	return engine.NewEngine(opts, outcomefile.NewReader(), orderfile.NewWriter(), guard.NewGuard(s.Path), clock.Now).
		WithMain(line.Head).
		WithReady(func() error { return check.Ready(s.Project, s.CheckCommand) }).
		WithFollow(engine.FollowOptions{Fetch: line.Fetch, Pull: pull, FetchEvery: domain.Span(s.FetchSeconds) * second,
			PullEvery: domain.Span(s.PullSeconds) * second})
}

// WHY: 別の形の版の記録でもループのフォルダを返さないと、ランナーが版の固定へ進めない
func Open(config string) (loop string, e *engine.Engine, ok bool, err error) {
	s, err := settings.Read(config)
	if err != nil {
		return "", nil, false, err
	}
	entries, err := recordfile.NewRecordReader(settings.Record(s.Loop)).Entries()
	if errors.Is(err, recordfile.ErrRecordOtherFormat) {
		return s.Loop, nil, false, err
	}
	if err != nil || len(entries) == 0 || entries[0].Kind() != domain.LoopStarted {
		return "", nil, false, message.Errorf("まだ始めていないループ。loopctl runner で始める", "The loop has not started yet. Start it with loopctl runner")
	}
	pinned, err := settings.Read(settings.Pinned(s.Loop))
	if err != nil {
		return "", nil, false, message.Errorf("ループを始めたときの設定の写しを読めない: %w",
			"Cannot read the config copy made when the loop started: %w", err)
	}
	return s.Loop, Build(pinned), true, nil
}

// WHY: 人の指示と答えはランナーと同じロックの下で書く。外すと同時の書き込みで記録が崩れる
func open(config string) (settings.Settings, recordStore, error) {
	s, err := settings.Read(config)
	if err != nil {
		return s, recordStore{}, err
	}
	path := settings.Record(s.Loop)
	return s, recordStore{port: recordfile.NewRecordFile(path, clock.Now, nil), reader: recordfile.NewRecordReader(path)}, nil
}

// WHY: 始めた後に元の設定の言語を変えると、続いているループの文の言語が途中で変わる
func Spoken(s settings.Settings) message.Language {
	// WHY: 開始の記録の追記に失敗すると写しだけが残り、写しを見ると直した設定の言語が効かない
	entries, err := recordfile.NewRecordReader(settings.Record(s.Loop)).Entries()
	if err == nil && (len(entries) == 0 || entries[0].Kind() != domain.LoopStarted) {
		return s.Language
	}
	if pinned, err := settings.Read(settings.Pinned(s.Loop)); err == nil {
		return pinned.Language
	}
	return s.Language
}

func say(w io.Writer, text string) {
	_, _ = fmt.Fprintln(w, text) // WHY: 書けないときは知らせる先が無く、終了コードで伝える
}

func fail(term terminal.Terminal, err error) int {
	term.Fail(err)
	return exitError
}
