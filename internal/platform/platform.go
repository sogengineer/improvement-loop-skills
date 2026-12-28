//declscope:core

package platform

import (
	"fmt"
	"runtime"
	"strings"
)

var Supported = []Target{
	{OS: "darwin", Arch: "arm64"},
	{OS: "darwin", Arch: "amd64"},
	{OS: "linux", Arch: "arm64"},
	{OS: "linux", Arch: "amd64"},
}

type Target struct {
	OS   string
	Arch string
}

func (t Target) BinaryName() string {
	return "loopctl-" + t.OS + "-" + t.Arch
}

type MismatchError struct {
	Running Target
	Want    Target
	Rosetta bool
}

func (e *MismatchError) Error() string {
	return Advice(e.Running, e.Want, e.Rosetta)
}

func Advice(running, want Target, rosetta bool) string {
	names := make([]string, 0, len(Supported))
	for _, t := range Supported {
		names = append(names, t.BinaryName())
	}
	var head string
	switch {
	case rosetta:
		head = fmt.Sprintf("loopctl: この実行ファイル（%s）は Rosetta の下で動いている。この機械には %s を置く（npm で入れたなら、arm64 版の Node で npm install -g improvement-loop@latest を流す）", running.BinaryName(), want.BinaryName())
	case want != Target{}:
		head = fmt.Sprintf("loopctl: この実行ファイル（%s）はこの機械に合わない。この機械には %s を置く", running.BinaryName(), want.BinaryName())
	default:
		head = fmt.Sprintf("loopctl: この機械の組（%s/%s）に合う実行ファイルは無い", running.OS, running.Arch)
	}
	return head + "。対応する実行ファイル: " + strings.Join(names, "・") +
		"。OS は `uname -s`（Darwin→darwin・Linux→linux）、CPU は `uname -m`（arm64・aarch64→arm64、x86_64→amd64）で選び、PATH の通った場所に置く"
}

func Check(goos, goarch string, translated bool) error {
	running := Target{OS: goos, Arch: goarch}
	if translated && goos == "darwin" && goarch == "amd64" {
		return &MismatchError{Running: running, Want: Target{OS: "darwin", Arch: "arm64"}, Rosetta: true}
	}
	for _, t := range Supported {
		if t == running {
			return nil
		}
	}
	return &MismatchError{Running: running}
}

func Current() error {
	return Check(runtime.GOOS, runtime.GOARCH, translated())
}
