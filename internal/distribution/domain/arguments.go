//declscope:core

package domain

import (
	"slices"
	"strings"
)

func TakesLoop(args []string) bool {
	return len(args) > 0 && slices.Contains([]string{"answer", "metrics", "runner", "start", "status", "steer"}, args[0])
}

func ConfigArgument(args []string) (config string, written bool) {
	for i, arg := range args {
		name, value, inline := strings.Cut(arg, "=")
		if name != "--config" && name != "-config" {
			continue
		}
		written, config = true, value
		if !inline && i+1 < len(args) {
			config = args[i+1]
		}
	}
	return config, written
}

// WHY: 引数の読み手は旗でない最初の語で読むのをやめるので、設定は動きの語のすぐ後ろに差し込む
func WithConfig(args []string, config string) []string {
	at := 1
	if len(args) > 1 && args[0] == "runner" && slices.Contains([]string{"instruct", "status", "resume", "service"}, args[1]) {
		at = 2
		if args[1] == "service" && len(args) > 2 && !strings.HasPrefix(args[2], "-") {
			at = 3
		}
	}
	out := append(append([]string{}, args[:at]...), "--config", config)
	return append(out, args[at:]...)
}
