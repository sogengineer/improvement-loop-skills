//declscope:core

package guards

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/guardsettings"
)

const settingsLocal = ".claude/settings.local.json"

// WHY: 相手が違うので ProjectTools には足さない。足すと、全テストの替え玉に要らない口が増える
type AgentSettings interface {
	MainRoot(project string) (string, bool)
	ReadSettings(path string) (map[string]any, error)
	KeepOutOfGit(root, relative string) error
	WithFreshRead(path, scratch string, act func(map[string]any)) error
	ChangeSettings(path, scratch string, change func(map[string]any) map[string]any) error
	PluginEnabled(cwd, plugin string) bool
	InstallPlugin(cwd, plugin string) (int, string)
}

type Report struct {
	OK    bool
	Path  string
	Lines []string
}

type Installer struct {
	agent AgentSettings
}

func NewInstaller(agent AgentSettings) Installer {
	return Installer{agent: agent}
}

func fail(path string, lines ...string) Report {
	return Report{Path: path, Lines: lines}
}

// WHY: コミットから外すより先に書くと、手元の許可の設定がコミットされうる
func (in Installer) Run(v guardsettings.Values) Report {
	if problems := v.Problems(); len(problems) > 0 {
		lines := make([]string, len(problems))
		for i, p := range problems {
			lines[i] = "config.yaml の値を直す（何も書かなかった）: " + p
		}
		return Report{Lines: lines}
	}
	project := v.ProjectDir()
	root, ok := in.agent.MainRoot(project)
	if !ok {
		return fail("", fmt.Sprintf("project-dir（%s）の git の本体のチェックアウトを求められない（git でない・サブモジュールは対象外）", project))
	}
	path, scratch := filepath.Join(root, filepath.FromSlash(settingsLocal)), filepath.Join(root, ".git")
	wanted := v.Wanted(guardsettings.Marketplace, guardsettings.DenyTemplate())
	current, err := in.agent.ReadSettings(path)
	if err != nil {
		return fail(path, "設定を読めない（直してから流し直す）: "+err.Error())
	}
	planned := guardsettings.Merge(current, wanted)
	if blockers := planned.Blockers(); len(blockers) > 0 {
		return fail(path, append(blockers, planned.Summary(false)...)...)
	}
	if err := in.agent.KeepOutOfGit(root, settingsLocal); err != nil {
		return fail(path, "設定を書かない（コミットされうる。人が決める）: "+err.Error())
	}
	var lines []string
	if !in.agent.PluginEnabled(project, wanted.Plugin()) {
		installed, refused := in.install(path, scratch, root, wanted)
		if refused != nil {
			return fail(path, refused...)
		}
		lines = append(lines, installed)
	}
	var applied []guardsettings.Merged
	err = in.agent.ChangeSettings(path, scratch, func(now map[string]any) map[string]any {
		m := guardsettings.Merge(now, wanted)
		applied = append(applied, m)
		if m.Added() && len(m.Blockers()) == 0 {
			return m.Settings()
		}
		return nil
	})
	if err != nil || len(applied) == 0 {
		return fail(path, append(lines, fmt.Sprintf("設定を書けない: %v", err))...)
	}
	merged := applied[len(applied)-1]
	if blockers := merged.Blockers(); len(blockers) > 0 {
		return fail(path, append(append(lines, blockers...), merged.Summary(false)...)...)
	}
	lines = append(lines, merged.Summary(true)...)
	if !in.agent.PluginEnabled(project, wanted.Plugin()) {
		return fail(path, append(lines, fmt.Sprintf("%s でプラグイン %s が効くと確かめられない", project, wanted.Plugin()))...)
	}
	return Report{OK: true, Path: path, Lines: lines}
}

// WHY: 入れる口は人の false も真に戻すので、書くのと同じロックの下で読み直し、切ってあれば入れない
func (in Installer) install(path, scratch, root string, wanted guardsettings.Wanted) (string, []string) {
	var code int
	var output string
	var stopped []string
	err := in.agent.WithFreshRead(path, scratch, func(now map[string]any) {
		fresh := guardsettings.Merge(now, wanted)
		if len(fresh.Blockers()) > 0 {
			stopped = append(fresh.Blockers(), fresh.Summary(false)...)
			return
		}
		code, output = in.agent.InstallPlugin(root, wanted.Plugin())
	})
	switch {
	case err != nil:
		return "", []string{"入れる前に設定を読み直せない: " + err.Error()}
	case stopped != nil:
		return "", stopped
	case code != 0:
		return "", []string{fmt.Sprintf("プラグイン %s を入れられない（終了コード %d）: %s", wanted.Plugin(), code, strings.TrimSpace(output))}
	}
	return fmt.Sprintf("プラグイン %s を手元の範囲（local）に入れた", wanted.Plugin()), nil
}
