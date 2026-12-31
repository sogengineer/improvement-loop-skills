//declscope:core

package makework

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const sandboxExec = "/usr/bin/sandbox-exec"

// WHY: コマンドを場所で断ると、リンクの先の実体が起こせるので、名で断る

//go:embed sandbox.sb
var sandboxRules string

// WHY: エージェントへ渡してよい変数だけを並べる。GitHub・git・ssh の認証は名に無いので渡らない
var passedEnv = []string{
	"HOME", "PATH", "USER", "LOGNAME", "SHELL", "LANG", "TERM", "CLAUDE_CONFIG_DIR",
	"HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "TTS_URL", "COREPACK_HOME", "PNPM_HOME", "ANYENV_ROOT", "NODENV_ROOT", "NVM_DIR", "VOLTA_HOME",
}

func agentEnv(job, browser, token string) []string {
	var env []string
	for _, pair := range os.Environ() {
		name, _, _ := strings.Cut(pair, "=")
		if slices.Contains(passedEnv, name) || strings.HasPrefix(name, "LC_") || strings.HasPrefix(name, "ANTHROPIC_") {
			env = append(env, pair)
		}
	}
	tmp := filepath.Join(job, "tmp")
	return append(env, "TMPDIR="+tmp, "CLAUDE_CODE_TMPDIR="+tmp, "FILM_BROWSER="+browser,
		"WAKARIUM_ORDER="+filepath.Join(job, orderName), "LOOP_STEP_AGENT=1", "CLAUDE_CODE_OAUTH_TOKEN="+token,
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

// WHY: 後の行が勝つ。ホームを断る→要る所だけ許す→残すべき物を断る→この動画のフォルダを許す、の順
func sandboxProfile(home, video, job, project string) string {
	at := func(parts ...string) string { return filepath.Join(append([]string{home}, parts...)...) }
	config, claude := os.Getenv("XDG_CONFIG_HOME"), os.Getenv("CLAUDE_CONFIG_DIR")
	if claude == "" {
		claude = at(".claude")
	}
	// WHY: gh は認証を鍵の置き場に持つ。読めると、写して名を変えた道具や security で取り出せる
	secrets := under(at("Library", "Keychains"), "/Library/Keychains",
		at(".config", "gh"), at(".ssh"), at(".netrc"), at(".git-credentials"), os.Getenv("GH_CONFIG_DIR"))
	if config != "" {
		secrets = append(secrets, under(filepath.Join(config, "gh"), filepath.Join(config, "git"))...)
	}
	writable := under(claude, at("Library"), at(".cache"), at(".npm"), at(".pnpm-store"), at(".local", "share", "pnpm"), at(".local", "state", "claude"))
	writable = append(writable, fmt.Sprintf("(regex #\"^%s/\\.claude\\.json\")", actual(home)))
	kept := under(video, project, config, at("Library", "LaunchAgents"), at("Library", "Keychains"))
	for _, name := range []string{"settings.json", "settings.local.json", "CLAUDE.md", "plugins", "hooks", "agents", "skills", "commands", "rules"} {
		kept = append(kept, under(filepath.Join(claude, name))...)
	}
	all := func(filters []string) string { return strings.Join(filters, " ") }
	return fmt.Sprintf(sandboxRules, all(secrets), all(under(home, "/opt/homebrew", "/usr/local")), all(writable), all(kept), all(under(job)))
}
