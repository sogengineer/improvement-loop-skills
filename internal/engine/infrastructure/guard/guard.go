//declscope:core

package guard

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/goccy/go-yaml"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/guards"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/guardsettings"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/agentsettings"
)

const claudeCLI = "claude"

type guard struct {
	config string
	agent  guards.AgentSettings
}

func NewGuard(config string) engine.GuardPort {
	return guard{config: config, agent: agentsettings.New(claudeCLI)}
}

// WHY: 文字列でない値を空にすると断れずに通るので、文字列でないと分かる形で写す
func text(raw map[string]any, key string) guardsettings.Text {
	switch v := raw[key].(type) {
	case nil:
		return guardsettings.NewText("")
	case string:
		return guardsettings.NewText(v)
	default:
		return guardsettings.NotText(guardsettings.Shown(v))
	}
}

func readConfig(path string) (map[string]any, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("設定を読めない: %w", err)
	}
	var raw map[string]any
	if err := yaml.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("設定を YAML として読めない（%s）: %w", path, err)
	}
	return raw, nil
}

func valuesOf(raw map[string]any) guardsettings.Values {
	return guardsettings.NewValues(text(raw, "repo"), text(raw, "project-dir"), text(raw, "worktrees-dir"), text(raw, "worktree-prefix"),
		text(raw, "main-branch"), text(raw, "ui-paths-regex"), text(raw, "ui-principles-file"),
		raw["auto-merge"] == true, raw["discussion-issues"] == true)
}

func Problems(raw map[string]any) []string { return valuesOf(raw).Problems() }

type refusal struct{ lines []string }

func (r refusal) Error() string {
	return "ガードを入れられない（直してから再開する）\n" + strings.Join(r.lines, "\n")
}

func (g guard) Install(_ context.Context) error {
	raw, err := readConfig(g.config)
	if err != nil {
		return err
	}
	report := guards.NewInstaller(g.agent).Run(valuesOf(raw))
	if report.OK {
		return nil
	}
	return refusal{lines: report.Lines}
}
