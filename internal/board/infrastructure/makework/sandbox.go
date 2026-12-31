//declscope:core

package makework

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const sandboxExec = "/usr/bin/sandbox-exec"

// WHY: コマンドを場所で断ると、リンクの先の実体が起こせるので、名で断る

//go:embed sandbox.sb
var sandboxRules string

// WHY: エージェントへ渡してよい変数だけを並べる。GitHub・git・ssh の認証は名に無いので渡らない
var passedEnv = []string{
	"HOME", "PATH", "USER", "LOGNAME", "SHELL", "LANG", "TERM",
	"HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "TTS_URL", "ANYENV_ROOT", "NODENV_ROOT", "NVM_DIR", "VOLTA_HOME",
}

// WHY: 利用者の設定や道具の控えに書けると、次のふだんの claude や pnpm が守りの外で動かすので、動画のフォルダに向ける
var ownDirs = map[string]string{
	"CLAUDE_CONFIG_DIR": "claude", "XDG_CACHE_HOME": "cache", "XDG_DATA_HOME": "data", "XDG_STATE_HOME": "state",
	"COREPACK_HOME": "cache/corepack", "PNPM_HOME": "data/pnpm", "npm_config_cache": "cache/npm",
}

// WHY: zsh のヒアドキュメントは TMPDIR でなく TMPPREFIX に書くので、向けないと守りの中で失敗する
func agentEnv(job, browser, token string) []string {
	var env []string
	for _, pair := range os.Environ() {
		name, _, _ := strings.Cut(pair, "=")
		if slices.Contains(passedEnv, name) || strings.HasPrefix(name, "LC_") || strings.HasPrefix(name, "ANTHROPIC_") {
			env = append(env, pair)
		}
	}
	for name, dir := range ownDirs {
		env = append(env, name+"="+filepath.Join(job, dir))
	}
	tmp := filepath.Join(job, "tmp")
	return append(env, "TMPDIR="+tmp, "CLAUDE_CODE_TMPDIR="+tmp, "TMPPREFIX="+filepath.Join(tmp, "zsh"),
		"FILM_BROWSER="+browser, "COREPACK_ENABLE_DOWNLOAD_PROMPT=0",
		"WAKARIUM_ORDER="+filepath.Join(job, orderName), "LOOP_STEP_AGENT=1", "CLAUDE_CODE_OAUTH_TOKEN="+token,
		// WHY: wakarium が持ち主を引く ps は setuid で守りの中から起こせないので、作業のプロセスの番号を渡す
		"WAKARIUM_OWNER_PID="+strconv.Itoa(os.Getpid()),
		"GH_CONFIG_DIR="+filepath.Join(tmp, "no-gh"), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0")
}

// WHY: 守りは実体の場所で効くので、リンクを解いて書く
func actual(path string) string {
	if target, err := filepath.EvalSymlinks(path); err == nil {
		return target
	}
	return path
}

func under(paths ...string) []string {
	var out []string
	for _, path := range paths {
		if filepath.IsAbs(path) {
			out = append(out, fmt.Sprintf("(subpath %q)", actual(path)))
		}
	}
	return out
}

// WHY: 版の管理の道具はホームの下に Node.js と claude を置くので、読めないと起こせない。認証を置かない場所だけを並べる
var toolDirs = []string{
	".anyenv", ".nodenv", ".nvm", ".volta", ".asdf", ".tool-versions", ".local/bin", ".local/share/claude", ".local/share/mise",
	".local/share/fnm", ".npm-global/bin", ".npm-global/lib", "Library/pnpm", "Library/Fonts",
}

var toolVariables = []string{"ANYENV_ROOT", "NODENV_ROOT", "NVM_DIR", "VOLTA_HOME"}

// WHY: ホームやその上を許すと、認証の控えまで読める
func narrower(home string, paths ...string) []string {
	return slices.DeleteFunc(paths, func(path string) bool {
		rest, err := filepath.Rel(actual(path), actual(home))
		return err == nil && rest != ".." && !strings.HasPrefix(rest, "../")
	})
}

// WHY: ホームの下は読むのを原則断るので、起こす道具・部品・描画用のブラウザ・この動画のフォルダだけを読めるようにする
func readable(home, job, plugin, browser, program string) []string {
	paths := []string{job, plugin}
	for _, dir := range toolDirs {
		paths = append(paths, filepath.Join(home, dir))
	}
	for _, name := range toolVariables {
		paths = append(paths, os.Getenv(name))
	}
	// WHY: ブラウザと claude は、隣のファイルも読む
	for _, file := range []string{browser, program} {
		if file != "" {
			paths = append(paths, file, filepath.Dir(actual(file)))
		}
	}
	return narrower(home, paths...)
}

// WHY: 守りの外が書く物と親を替えられると、リンクの先へ書かされ、消したフォルダも作り直される
func kept(job string) []string {
	job = actual(job)
	out := under(filepath.Join(job, "material"))
	for _, name := range []string{"", "film", orderName, workLog, projectMade} {
		out = append(out, fmt.Sprintf("(literal %q)", filepath.Join(job, name)))
	}
	return out
}

// WHY: 後の行が勝つ。読み書きとも、広く断ってから要る物だけを許し、最後に認証の置き場を断り直す
func sandboxProfile(home, job, project string, reads []string, shut []int) string {
	at := func(parts ...string) string { return filepath.Join(append([]string{home}, parts...)...) }
	config := os.Getenv("XDG_CONFIG_HOME")
	// WHY: gh は認証を鍵の置き場に持つ。読めると、写して名を変えた道具や security で取り出せる
	secrets := under(at("Library", "Keychains"), "/Library/Keychains", at(".claude.json"),
		at(".config", "gh"), at(".ssh"), at(".netrc"), at(".git-credentials"), os.Getenv("GH_CONFIG_DIR"))
	if config != "" {
		secrets = append(secrets, under(filepath.Join(config, "gh"), filepath.Join(config, "git"))...)
	}
	all := func(filters []string) string { return strings.Join(filters, " ") }
	// WHY: localhost: の指定は ::ffff: の形の宛先を通すので、番号だけで断る
	ports := make([]string, len(shut))
	for i, port := range shut {
		ports[i] = fmt.Sprintf(`"*:%d"`, port)
	}
	hidden := under(home, project, config, os.Getenv("GH_CONFIG_DIR"))
	return fmt.Sprintf(sandboxRules, all(secrets), all(under(job)), all(hidden), all(under(reads...)), all(ports), all(kept(job)))
}
