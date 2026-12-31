//declscope:core

package makework

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/videomake"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/source"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/userdir"
)

const (
	checkLimit = 3 * time.Minute
	// WHY: 部品の取り込みと描画の一時ファイルが収まる空き。足りないと長く作った後で落ちる
	freeKB        = 2 << 20
	freeColumn    = 3
	minimumPlugin = "0.6.0"
	pluginName    = "wakarium@wakarium"
)

// WHY: 何も導入しないので、足りない物は名と直し方を返して人が直す
type Need struct {
	Name string
	Fix  message.Text
}

type Fault struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// WHY: Needs か Faults があれば始めていない
type Answer struct {
	Needs   []Need
	Faults  []Fault
	Refused videomake.Refusal
}

var fixes = map[string]message.Text{
	"wakarium": message.New("claude plugin install wakarium@wakarium で 0.6.0 以上を入れる", "Install version 0.6.0 or later: claude plugin install wakarium@wakarium"),
	"sandbox":  message.New("解説動画は Mac だけで作れる（sandbox-exec が要る）", "Videos can only be made on a Mac (sandbox-exec is required)"),
	"claude":   message.New("ループの設定の起動の文を claude にする", "Set the loop's agent command to claude"),
	"token": message.New("端末で claude setup-token を流し、出た文字列を ~/.config/improvement-loop/board.json の filmClaudeToken に書く",
		"Run claude setup-token in a terminal and set the token as filmClaudeToken in ~/.config/improvement-loop/board.json"),
	"github-token": message.New("GH_TOKEN と GITHUB_TOKEN（GH_ENTERPRISE_TOKEN も）を外した端末で、この画面を起こし直す",
		"Restart this screen from a terminal where GH_TOKEN, GITHUB_TOKEN and the GH_ENTERPRISE_TOKEN variants are unset"),
	"disk":    message.New("ディスクの空きを 2GB 以上にする", "Free at least 2 GB of disk space"),
	"node":    message.New("Node.js 22.18 以上を入れる", "Install Node.js 22.18 or later"),
	"pnpm":    message.New("端末で corepack enable pnpm を流す", "Run corepack enable pnpm in a terminal"),
	"ffmpeg":  message.New("端末で brew install ffmpeg を流す", "Run brew install ffmpeg in a terminal"),
	"ffprobe": message.New("端末で brew install ffmpeg を流す", "Run brew install ffmpeg in a terminal"),
	"browser": message.New("Chrome Headless Shell を手元に置き、~/.config/improvement-loop/board.json の filmBrowser に場所を書く",
		"Put Chrome Headless Shell on this Mac and set its path as filmBrowser in ~/.config/improvement-loop/board.json"),
	"engine": message.New("声のエンジンを起こすか、~/.config/improvement-loop/board.json の voiceEngine に起こし方（実行ファイルと引数の並び）を書く",
		"Start the voice engine, or set voiceEngine (the program and its arguments) in ~/.config/improvement-loop/board.json"),
}

func need(name string) Need { return Need{Name: name, Fix: fixes[name]} }

// WHY: エージェントは利用者の他のプロセスの環境を読めるので、認証の変数がある間は始めない
var githubTokens = []string{"GH_TOKEN", "GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN"}

func githubNeeds() []Need {
	if slices.ContainsFunc(githubTokens, func(name string) bool { return os.Getenv(name) != "" }) {
		return []Need{need("github-token")}
	}
	return nil
}

func installedPlugin() (string, error) {
	claude, err := userdir.Base("CLAUDE_CONFIG_DIR", ".claude")
	if err != nil {
		return "", err
	}
	var installed struct {
		Plugins map[string][]struct {
			InstallPath string `json:"installPath"`
		} `json:"plugins"`
	}
	raw, err := os.ReadFile(filepath.Join(claude, "plugins", "installed_plugins.json"))
	if err == nil {
		err = json.Unmarshal(raw, &installed)
	}
	if found := installed.Plugins[pluginName]; err == nil && len(found) > 0 {
		return found[0].InstallPath, nil
	}
	return "", message.Errorf("wakarium が入っていない", "wakarium is not installed")
}

func atLeast(version, minimum string) bool {
	have, want := strings.Split(version, "."), strings.Split(minimum, ".")
	for i := range want {
		a, b := 0, 0
		if i < len(have) {
			a, _ = strconv.Atoi(have[i]) // WHY: 読めない版は0と数え、足りないになる
		}
		b, _ = strconv.Atoi(want[i]) // WHY: こちらで書いた版なので読める
		if a != b {
			return a > b
		}
	}
	return true
}

func (s *Studio) pluginReady() (string, bool) {
	plugin, err := s.plugin()
	if err != nil {
		return "", false
	}
	var manifest struct {
		Version string `json:"version"`
	}
	raw, err := os.ReadFile(filepath.Join(plugin, ".claude-plugin", "plugin.json"))
	return plugin, err == nil && json.Unmarshal(raw, &manifest) == nil && atLeast(manifest.Version, minimumPlugin)
}

// WHY: wakarium はブラウザを取りに行かないので、手元にある物をこちらで探して渡す
func findBrowser() string {
	for _, given := range []string{source.FilmBrowser(), os.Getenv("FILM_BROWSER")} {
		if given != "" {
			return given
		}
	}
	cache := os.Getenv("PLAYWRIGHT_BROWSERS_PATH")
	if cache == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		cache = filepath.Join(home, ".cache", "ms-playwright")
		if runtime.GOOS == "darwin" {
			cache = filepath.Join(home, "Library", "Caches", "ms-playwright")
		}
	}
	found, _ := filepath.Glob(filepath.Join(cache, "chromium_headless_shell-*", "*", "*headless*shell")) // WHY: 型は決め打ちで壊れない
	if len(found) == 0 {
		return ""
	}
	slices.Sort(found)
	return found[len(found)-1]
}

func enoughDisk(ctx context.Context, dir string) bool {
	out, err := bounded.Command(ctx, "df", "-Pk", dir).Output()
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	fields := strings.Fields(lines[len(lines)-1])
	if err != nil || len(fields) <= freeColumn {
		return false
	}
	free, err := strconv.Atoi(fields[freeColumn])
	return err == nil && free >= freeKB
}

// WHY: 終了コードは足りないときも1なので、出力が読めれば読めたとする
func scriptReply(ctx context.Context, into any, env []string, script string, args ...string) error {
	cmd := bounded.GroupCommand(ctx, "node", append([]string{script}, args...)...)
	cmd.Env = env
	out, runErr := cmd.Output()
	if err := json.Unmarshal(out, into); err != nil {
		return message.Errorf("wakarium の点検の返事を読めない: %w", "cannot read the wakarium check reply: %w", errors.Join(err, runErr))
	}
	return nil
}

func (s *Studio) needs(ctx context.Context, target videomake.Target) ([]Need, string, error) {
	needs := githubNeeds()
	plugin, ready := s.pluginReady()
	if !ready {
		needs = append(needs, need("wakarium"))
	}
	if _, err := exec.LookPath(s.sandbox); err != nil {
		needs = append(needs, need("sandbox"))
	}
	if _, _, err := source.FilmAgent(target.Loop()); err != nil {
		needs = append(needs, need("claude"))
	}
	if source.FilmClaudeToken() == "" {
		needs = append(needs, need("token"))
	}
	if !enoughDisk(ctx, s.root) {
		needs = append(needs, need("disk"))
	}
	if _, err := exec.LookPath("node"); err != nil {
		return append(needs, need("node")), plugin, nil
	}
	if !ready {
		return needs, plugin, nil
	}
	_ = s.engine(ctx) // WHY: ここで落とすと画面に出ない。起こせなければ下の点検が、足りない物と直し方で返す
	var reply struct {
		Items []struct {
			Name string `json:"name"`
			OK   bool   `json:"ok"`
		} `json:"items"`
	}
	env := append(os.Environ(), "FILM_BROWSER="+findBrowser(), "TTS_URL="+s.engineURL)
	if err := scriptReply(ctx, &reply, env, filepath.Join(plugin, "template", "scripts", "preflight.ts")); err != nil {
		return nil, plugin, err
	}
	for _, item := range reply.Items {
		if !item.OK {
			needs = append(needs, need(item.Name))
		}
	}
	return needs, plugin, nil
}

// WHY: order.ts は材料のファイルがあるかも見るので、空の材料を置いた別のフォルダで照らす
func (s *Studio) faults(ctx context.Context, plugin string, order videomake.Order) ([]Fault, error) {
	dir, err := os.MkdirTemp(s.root, "check-*")
	if err != nil {
		return nil, message.Errorf("注文を照らす場所を作れない: %w", "cannot create the order check folder: %w", err)
	}
	defer func() {
		_ = os.RemoveAll(dir) // WHY: 残っても次の照らしは別の名を使う
	}()
	raw, err := ticket("check", dir, order)
	if err != nil {
		return nil, message.Errorf("動画の注文を組み立てられない: %w", "cannot assemble the video order: %w", err)
	}
	path := filepath.Join(dir, orderName)
	for name, body := range map[string][]byte{orderName: raw, pullName: nil, "body.md": nil, "diff.patch": nil} {
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o600); err != nil {
			return nil, message.Errorf("注文を照らす場所に書けない: %w", "cannot write the order to check: %w", err)
		}
	}
	var reply struct {
		Errors []Fault `json:"errors"`
	}
	env := append(os.Environ(), "TTS_URL="+s.engineURL)
	err = scriptReply(ctx, &reply, env, filepath.Join(plugin, "template", "scripts", "order.ts"), "check", path)
	return reply.Errors, err
}

func (s *Studio) check(ctx context.Context, target videomake.Target, order videomake.Order) (Answer, error) {
	ctx, cancel := context.WithTimeout(ctx, checkLimit)
	defer cancel()
	needs, plugin, err := s.needs(ctx, target)
	if err != nil || len(needs) > 0 {
		return Answer{Needs: needs}, err
	}
	faults, err := s.faults(ctx, plugin, order)
	return Answer{Faults: faults}, err
}

// WHY: 始めなかった注文も直前の注文に残す。残さないと、直した後に全部を入れ直すことになる
func (s *Studio) remember(target videomake.Target, order videomake.Order) error {
	release, err := s.Flow.Store.Gate()
	if err != nil {
		return err
	}
	defer release()
	state, err := s.Flow.Store.Load()
	if err != nil {
		return err
	}
	var made, next *videomake.Job
	if job, has := state.Made(); has {
		made = &job
	}
	if job, has := state.Next(); has {
		next = &job
	}
	last := videomake.NewJob("", target, order)
	return s.Flow.Store.Save(videomake.NewState(made, next, &last))
}

func (s *Studio) asked(ctx context.Context, target videomake.Target, order videomake.Order, begin func() (videomake.Refusal, error)) (Answer, error) {
	answer, err := s.check(ctx, target, order)
	if err != nil {
		return answer, err
	}
	if len(answer.Needs)+len(answer.Faults) > 0 {
		return answer, s.remember(target, order)
	}
	answer.Refused, err = begin()
	return answer, err
}

func (s *Studio) Ask(ctx context.Context, target videomake.Target, order videomake.Order) (Answer, error) {
	return s.asked(ctx, target, order, func() (videomake.Refusal, error) { return s.Flow.Ask(target, order) })
}

func (s *Studio) Remake(ctx context.Context, current string, order videomake.Order) (Answer, error) {
	state, err := s.Flow.Store.Load()
	if err != nil {
		return Answer{}, err
	}
	job, has := state.Next()
	if !has {
		job, has = state.Made()
	}
	if !has || job.ID() != current {
		return Answer{Refused: videomake.RefusedStale}, nil
	}
	return s.asked(ctx, job.Target(), order, func() (videomake.Refusal, error) { return s.Flow.Remake(current, order) })
}

// WHY: 続きもエージェントを起こすので、認証の変数は頼むときと同じに点検する
func (s *Studio) Continue(id string) (Answer, error) {
	if needs := githubNeeds(); len(needs) > 0 {
		return Answer{Needs: needs}, nil
	}
	refused, err := s.Flow.Continue(id)
	return Answer{Refused: refused}, err
}
