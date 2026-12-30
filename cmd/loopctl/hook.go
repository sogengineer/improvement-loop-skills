package main

import (
	"io"
	"sort"

	"github.com/sogengineer/improvement-loop-skills/internal/hooks/commentpolicy"
	"github.com/sogengineer/improvement-loop-skills/internal/hooks/hookio"
	"github.com/sogengineer/improvement-loop-skills/internal/hooks/propertyguard"
	"github.com/sogengineer/improvement-loop-skills/internal/hooks/prpermission"
	"github.com/sogengineer/improvement-loop-skills/internal/hooks/uiprinciples"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/infrastructure/locale"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/interface/terminal"
)

// WHY: hooks.json はこの名で起こすので、名を変えると使い方の誤りになりフックが判定しない
var hooks = map[string]hookio.Hook{
	"pr-permission":  prpermission.Main,
	"property-guard": propertyguard.Main,
	"ui-principles":  uiprinciples.Main,
	"comment-policy": commentpolicy.Main,
}

//declscope:shared
func runHook(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) != 1 || hooks[args[0]] == nil {
		names := make([]string, 0, len(hooks))
		for name := range hooks {
			names = append(names, name)
		}
		sort.Strings(names)
		listed := message.New("%s", "%s", names[0])
		for _, name := range names[1:] {
			listed = message.New("%s｜%s", "%s|%s", listed, name)
		}
		terminal.New(stdout, stderr, locale.Detect()).Warn(message.New("使い方: loopctl hook <%s>", "Usage: loopctl hook <%s>", listed))
		return 2
	}
	return hookio.Run(args[0], hooks[args[0]], stdin, hookio.OSEnv(), stdout, stderr)
}
