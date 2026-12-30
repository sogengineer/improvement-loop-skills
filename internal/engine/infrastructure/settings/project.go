//declscope:core

package settings

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/goccy/go-yaml"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

type projectFile struct {
	Summary      string              `yaml:"product-summary"`
	Persona      string              `yaml:"user-persona"`
	Axes         []map[string]string `yaml:"impact-axes"`
	Legal        []map[string]string `yaml:"legal-viewpoints"`
	Market       []map[string]string `yaml:"market-topics"`
	Observations []map[string]string `yaml:"observation-sources"`
	Refactor     *refactorQuota      `yaml:"refactor-quota"`
	AgentsFile   string              `yaml:"agents-file"`
	Decisions    string              `yaml:"decisions-file"`
	Requirements string              `yaml:"requirements-dir"`
	Irreversible string              `yaml:"irreversible-paths-regex"`
	Consent      string              `yaml:"consent-screen-file"`
	Terms        string              `yaml:"terms-check-file"`
	CommentRule  string              `yaml:"comment-policy-file"`
	UIRules      string              `yaml:"ui-principles-file"`
	DesignSystem string              `yaml:"design-system-file"`
	Verify       string              `yaml:"verify"`
	TestCommand  string              `yaml:"test-command"`
	CheckCommand string              `yaml:"check-command"`
	BuildCommand string              `yaml:"build-command"`
	Harness      struct {
		Areas []any `yaml:"areas"`
	} `yaml:"harness"`
}

type refactorQuota struct {
	Window int `yaml:"window"`
	Max    int `yaml:"max"`
	Min    int `yaml:"min"`
}

const valueKeyName = "core-value"

// WHY: none は「動かせる物が無い」の印なので、そのまま書くと依頼文が動かし方として伝える
const verifyNone = "none"

func ReadProject(path string) (engine.Project, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return engine.Project{}, message.Errorf("設定を読めない: %w", "Cannot read the settings: %w", err)
	}
	var f projectFile
	var keys map[string]any
	if err := errors.Join(yaml.Unmarshal(raw, &f), yaml.Unmarshal(raw, &keys)); err != nil {
		return engine.Project{}, message.Errorf("設定を YAML として読めない（%s）: %w", "Cannot read the settings as YAML (%s): %w", path, err)
	}
	p := engine.Project{Summary: f.Summary, Persona: f.Persona, Value: valueKey(keys),
		Axes: pairs(f.Axes, "軸", "問い"), Legal: pairs(f.Legal, "観点", "問い"), Market: pairs(f.Market, "分野", "見るもの"),
		AgentsFile: f.AgentsFile, Decisions: f.Decisions, Requirements: f.Requirements, Irreversible: f.Irreversible,
		Consent: f.Consent, Terms: f.Terms, CommentRule: f.CommentRule, UIRules: f.UIRules, DesignSystem: f.DesignSystem,
		TestCommand: f.TestCommand, CheckCommand: f.CheckCommand, BuildCommand: f.BuildCommand}
	if strings.TrimSpace(f.Verify) != verifyNone {
		p.Verify = f.Verify
	}
	for _, o := range f.Observations {
		p.Observations = append(p.Observations, fmt.Sprintf("%s（見るもの: %s。取り方: %s。載せてよいもの: %s）", o["名前"], o["見るもの"], o["取り方"], o["載せてよいもの"]))
	}
	for _, a := range f.Harness.Areas {
		if m, ok := a.(map[string]any); ok {
			p.Areas = append(p.Areas, fmt.Sprint(m["name"]))
			continue
		}
		p.Areas = append(p.Areas, fmt.Sprint(a))
	}
	if q := f.Refactor; q != nil && q.Window > 0 {
		p.RefactorRule = fmt.Sprintf("直近 %d 本の PR のうち %d 本まで。%d 本未満なら、その周のテーマの1つをリファクタリングにする", q.Window, q.Max, q.Min)
	}
	return p, nil
}

func pairs(rows []map[string]string, name, text string) []engine.Pair {
	out := make([]engine.Pair, 0, len(rows))
	for _, r := range rows {
		out = append(out, engine.Pair{Name: r[name], Text: r[text]})
	}
	return out
}

func valueKey(keys map[string]any) string {
	if v, ok := keys[valueKeyName].(string); ok {
		return v
	}
	return ""
}
