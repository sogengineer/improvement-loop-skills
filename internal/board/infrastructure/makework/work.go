//declscope:core

package makework

import (
	"context"
	_ "embed"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/makeflow"
	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/videomake"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/source"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/agent"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/usercache"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/userstate"
)

const (
	agentLimit   = 3 * time.Hour
	projectLimit = 5 * time.Minute
	reasonLimit  = 300
	projectMade  = "project.made"
	workLog      = "work.log"
	// WHY: AskUserQuestion を許すと、人の居ない所で問いを待って止まる
	allowedTools = "Read,Write,Edit,Glob,Grep,Bash,Agent,Skill,TodoWrite"
	deniedTools  = "AskUserQuestion,Bash(gh *),Bash(git *),Bash(ssh *),WebFetch,WebSearch"
	skipsAsking  = "--dangerously-skip-permissions"
)

//go:embed work.md
var workBrief string

// WHY: 欄の関数は試験が偽に替える。store と同じ場所（root）のロックも扱う
type Studio struct {
	Flow                             *makeflow.Flow
	root, voices, sandbox, engineURL string
	plugin                           func() (string, error)
	spawn                            func(args []string, dir, log string, lock *os.File) error
	wait                             func(context.Context, domain.Span) error
	now                              func() domain.Instant
}

// WHY: exe は切り離して起こす loopctl。Mac のアプリから使うときは自分の実行ファイルでない
func NewStudio(exe string) (*Studio, error) {
	store, err := NewStore()
	if err != nil {
		return nil, err
	}
	base, err := userstate.Dir()
	if err != nil {
		return nil, err
	}
	voices, err := usercache.Dir("voices")
	if err != nil {
		return nil, err
	}
	s := &Studio{root: filepath.Join(base, "video"), voices: voices, sandbox: sandboxExec, engineURL: engineAddress(),
		plugin: installedPlugin, wait: clock.Wait, now: clock.Now}
	s.spawn = func(args []string, dir, log string, lock *os.File) error { return detach(exe, args, dir, log, lock) }
	s.Flow = &makeflow.Flow{Store: store, Start: s.start, Halt: func(id string) error { return halt(store.Dir(id)) }}
	return s, nil
}

// WHY: 起こす側がロックを取って子へ渡す。子が取ると、取る前の間が止まって見える
func (s *Studio) start(id string) error {
	lock, err := oslock.TryLock(filepath.Join(s.root, workLock))
	if err != nil {
		return err
	}
	defer func() {
		_ = lock.Close() // WHY: 子が同じロックを持ち続けるので、親の側を閉じても外れない
	}()
	if _, err := s.noteShut(nil); err != nil {
		return err
	}
	dir := s.Flow.Store.Dir(id)
	return s.spawn([]string{"video", "work", id}, dir, filepath.Join(dir, workLog), lock)
}

func (s *Studio) workingLock() (*os.File, error) {
	path := filepath.Join(s.root, workLock)
	if lock := inheritedLock(path); lock != nil {
		return lock, nil
	}
	return oslock.TryLock(path)
}

// WHY: 切り離したプロセスの本体。作業のロックは、結果を状態に書くまで持つ
func (s *Studio) Work(ctx context.Context, id string) error {
	lock, err := s.workingLock()
	if err != nil {
		return err
	}
	release := func() {
		_ = lock.Close() // WHY: 2度目の誤りは、もう外れているという意味
	}
	defer release()
	if err := errors.Join(lock.Truncate(0), writeOwner(lock)); err != nil {
		return message.Errorf("作業のロックに書けない: %w", "cannot write the work lock: %w", err)
	}
	state, err := s.Flow.Store.Load()
	if err != nil {
		return err
	}
	job, has := state.Next()
	if !has || job.ID() != id {
		return nil
	}
	dir := s.Flow.Store.Dir(id)
	// WHY: 前の実行の子が残ったまま続けると、同じフォルダに2つのエージェントが書く
	if err := halt(dir); err != nil {
		return err
	}
	jobs := store{dir: s.root}
	if err := jobs.renew(id); err != nil {
		return err
	}
	passed, err := s.Flow.Passes(id)
	if err != nil {
		return err
	}
	var cause *videomake.Failure
	if !passed {
		if err := s.film(ctx, job); err != nil {
			failure := failureOf(err)
			cause = &failure
		}
	}
	// WHY: 照らした後に残った子が書き替えないよう、照らす前に締め出す
	if err := errors.Join(halt(dir), jobs.seal(id)); err != nil {
		return err
	}
	return s.Flow.Settle(id, cause, release)
}

func writeOwner(lock *os.File) error {
	_, err := lock.WriteAt([]byte(strconv.Itoa(os.Getpid())), 0)
	return err
}

func failureOf(err error) videomake.Failure {
	kind := videomake.KindInternal
	var limit *wrap.UsageLimitError
	switch {
	case errors.As(err, &limit):
		kind = videomake.KindQuota
	case errors.Is(err, context.DeadlineExceeded):
		kind = videomake.KindTimeout
	}
	why := []rune(err.Error())
	return videomake.NewFailure(kind, "", string(why[:min(len(why), reasonLimit)]), true)
}

func (s *Studio) film(ctx context.Context, job videomake.Job) error {
	dir := s.Flow.Store.Dir(job.ID())
	head, err := exportMaterial(ctx, filepath.Join(dir, "material"), job.Target())
	if err != nil {
		return err
	}
	if err := s.Flow.Head(job.ID(), head); err != nil {
		return err
	}
	// WHY: 作っている間は engine が片付けないので、番の落ちた声のエンジンはエージェントが起きる前にここで起こし直す
	if err := s.sweepOrphan(); err != nil {
		return err
	}
	if err := s.engine(ctx); err != nil {
		return err
	}
	plugin, err := s.plugin()
	if err != nil {
		return err
	}
	run, _ := store{dir: s.root}.run(job.ID())
	if err := newProject(ctx, plugin, dir, run); err != nil {
		return err
	}
	return s.direct(ctx, job, plugin)
}

// WHY: 途中で落ちた new-project は空でないフォルダを残し、次は断るので、作り終えた印が無ければ消す
func newProject(ctx context.Context, plugin, dir, run string) error {
	made := filepath.Join(dir, projectMade)
	if _, err := os.Stat(made); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	project := filepath.Join(run, "film")
	if _, err := os.Stat(filepath.Join(project, "status.json")); errors.Is(err, fs.ErrNotExist) {
		if err := os.RemoveAll(project); err != nil {
			return message.Errorf("作りかけの作業フォルダを消せない: %w", "cannot remove the half made project: %w", err)
		}
		ctx, cancel := context.WithTimeout(ctx, projectLimit)
		defer cancel()
		cmd := bounded.GroupCommand(ctx, "node", filepath.Join(plugin, "tools", "new-project.ts"), project)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			return message.Errorf("wakarium の作業フォルダを作れない: %w %s", "cannot create the wakarium project: %w %s", err, string(out))
		}
	}
	return os.WriteFile(made, nil, 0o600)
}

// WHY: --mcp-config・--add-dir・道具の並びは続く字も値に読むので、すぐ後ろは別の旗か終わりにする
func agentArgs(words []string, plugin, dir string) []string {
	var args []string
	for _, word := range words {
		if word != skipsAsking {
			args = append(args, word)
		}
	}
	return append(args, "--output-format", settings.StreamFormat, "--verbose", "--permission-mode", "dontAsk",
		"--no-session-persistence", "--mcp-config", `{"mcpServers":{}}`, "--strict-mcp-config",
		"--plugin-dir", plugin, "--add-dir", dir, "--allowedTools", allowedTools, "--disallowedTools", deniedTools)
}

func (s *Studio) direct(ctx context.Context, job videomake.Job, plugin string) error {
	// WHY: 守りが無いまま起こすと、エージェントが GitHub へ書ける
	if _, err := exec.LookPath(s.sandbox); err != nil {
		return message.Errorf("GitHub へ書けなくする守り（sandbox-exec）が無いので、作らない", "not making the video: the sandbox (sandbox-exec) is missing")
	}
	// WHY: 守りの中では鍵の置き場を読めないので、無いまま起こすとログインできずに落ちる
	token := source.FilmClaudeToken()
	if token == "" {
		return message.Errorf("動画を作る用の Claude の認証の文字列が無いので、作らない", "not making the video: the Claude token for videos is missing")
	}
	words, project, err := source.FilmAgent(job.Target().Loop())
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return message.Errorf("ホームの場所を引けない: %w", "cannot find the home directory: %w", err)
	}
	dir := s.Flow.Store.Dir(job.ID())
	program, err := exec.LookPath(words[0])
	if err != nil {
		return message.Errorf("claude が見つからないので、作らない: %w", "not making the video: claude is missing: %w", err)
	}
	browser := findBrowser()
	shut, err := s.shut(ctx)
	if err != nil {
		return err
	}
	run, _ := store{dir: s.root}.run(job.ID())
	profile := sandboxProfile(home, run, project, readable(home, dir, plugin, browser, program), shut)
	argv := append([]string{s.sandbox, "-p", profile}, agentArgs(words, plugin, dir)...)
	ctx, cancel := context.WithTimeout(ctx, agentLimit)
	defer cancel()
	_, _, err = agent.NewAgent(argv, agentEnv(run, browser, token)).Run(ctx, "", "", run, workBrief)
	if ctx.Err() != nil {
		return message.Errorf("時間の上限（%s）で止めた: %w", "stopped at the time limit (%s): %w", agentLimit.String(), ctx.Err())
	}
	return err
}
