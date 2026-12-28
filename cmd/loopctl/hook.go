package main

import (
	"io"
	"sort"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/hooks/commentpolicy"
	"github.com/sogengineer/improvement-loop-skills/internal/hooks/hookio"
	"github.com/sogengineer/improvement-loop-skills/internal/hooks/propertyguard"
	"github.com/sogengineer/improvement-loop-skills/internal/hooks/prpermission"
	"github.com/sogengineer/improvement-loop-skills/internal/hooks/uiprinciples"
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
		say(stderr, "使い方: loopctl hook <"+strings.Join(names, "｜")+">")
		return 2
	}
	return hookio.Run(args[0], hooks[args[0]], stdin, hookio.OSEnv(), stdout, stderr)
}
