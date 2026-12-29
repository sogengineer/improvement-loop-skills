//declscope:core

// WHY: ランナーの process は子を別の組に分けるので使わない。分けると、リース切れで組を止めても残る
package agent

import (
	"bytes"
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const usageNotReported = "not_reported"

var wakeAtPattern = regexp.MustCompile(`\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:Z|[+-]\d{2}:\d{2})`)

type agent struct {
	argv    []string
	env     []string
	noModel bool
}

func NewAgent(argv, env []string) wrap.AgentPort {
	return &agent{argv: argv, env: env}
}

// WHY: codex などに --model で役割のモデルを足すと、知らないモデルの名で落ちる
func NewPlainAgent(argv, env []string) wrap.AgentPort {
	return &agent{argv: argv, env: env, noModel: true}
}

func (a *agent) Run(ctx context.Context, model, _, cwd, brief string) (string, domain.Usage, error) {
	argv := append([]string(nil), a.argv...)
	if !a.noModel {
		argv = withModel(a.argv, model)
	}
	cmd := bounded.Command(ctx, argv[0], argv[1:]...)
	cmd.Dir, cmd.Env, cmd.Stdin = cwd, a.env, strings.NewReader(brief)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	runErr := cmd.Run()
	return readEnd(out.String(), errOut.String(), runErr)
}

func readEnd(stdout, stderr string, runErr error) (string, domain.Usage, error) {
	final, found := lastResult(stdout)
	if !found {
		if runErr != nil {
			return "", domain.NewMissingUsage(usageNotReported), classify(stderr+plainText(stdout), nil, runErr)
		}
		return strings.TrimSpace(stdout), domain.NewMissingUsage(usageNotReported), nil
	}
	usage := domain.NewUsage(final.Usage.Input, final.Usage.Output, final.Usage.CacheRead+final.Usage.CacheCreate)
	if final.IsError || runErr != nil || (final.Result == "" && len(final.Denials) > 0) {
		return "", usage, classify(final.Result+stderr, final.Denials, runErr)
	}
	return final.Result, usage, nil
}

func withModel(base []string, model string) []string {
	argv := append([]string(nil), base...)
	if model != "" && !HasFlag(argv[1:], "--model") {
		argv = append(argv, "--model", model)
	}
	return argv
}

func HasFlag(words []string, flag string) bool {
	return slices.ContainsFunc(words, func(w string) bool { return w == flag || strings.HasPrefix(w, flag+"=") })
}

func classify(text string, denials []denial, runErr error) error {
	low := strings.ToLower(text)
	switch {
	case len(denials) > 0:
		ops := make([]string, 0, len(denials))
		for _, d := range denials {
			ops = append(ops, d.Tool)
		}
		return &wrap.DeniedError{Operations: ops}
	case strings.Contains(low, "usage limit") || strings.Contains(low, "limit reached"):
		return &wrap.UsageLimitError{WakeAt: wakeAtPattern.FindString(text)}
	case strings.Contains(low, "overloaded") || strings.Contains(low, "connection") || strings.Contains(low, "network"):
		return &wrap.ProviderDownError{WakeAt: wakeAtPattern.FindString(text)}
	}
	if runErr == nil {
		runErr = message.Errorf("エージェントが誤りで終わった", "The agent ended with an error")
	}
	return message.Errorf("エージェントが失敗した: %w", "The agent failed: %w", runErr)
}
