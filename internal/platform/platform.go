//declscope:core

package platform

import (
	"runtime"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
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
	return (&MismatchError{Running: running, Want: want, Rosetta: rosetta}).Text().In(message.Japanese)
}

func (e *MismatchError) Text() message.Text {
	names := message.New("%s", "%s", Supported[0].BinaryName())
	for _, t := range Supported[1:] {
		names = message.New("%s・%s", "%s, %s", names, t.BinaryName())
	}
	head := message.New("loopctl: この機械の組（%s/%s）に合う実行ファイルは無い", "loopctl: there is no executable for this machine (%s/%s)", e.Running.OS, e.Running.Arch)
	switch {
	case e.Rosetta:
		head = message.New("loopctl: この実行ファイル（%s）は Rosetta の下で動いている。この機械には %s を置く（npm で入れたなら、arm64 版の Node で npm install -g improvement-loop@latest を流す）",
			"loopctl: this executable (%s) is running under Rosetta. Put %s on this machine (if you installed with npm, run npm install -g improvement-loop@latest with the arm64 build of Node)",
			e.Running.BinaryName(), e.Want.BinaryName())
	case e.Want != Target{}:
		head = message.New("loopctl: この実行ファイル（%s）はこの機械に合わない。この機械には %s を置く",
			"loopctl: this executable (%s) does not fit this machine. Put %s on this machine", e.Running.BinaryName(), e.Want.BinaryName())
	}
	return message.New("%s。対応する実行ファイル: %s。OS は `uname -s`（Darwin→darwin・Linux→linux）、CPU は `uname -m`（arm64・aarch64→arm64、x86_64→amd64）で選び、PATH の通った場所に置く",
		"%s. Supported binaries: %s. Choose the OS with `uname -s` (Darwin -> darwin, Linux -> linux) and the CPU with `uname -m` (arm64 or aarch64 -> arm64, x86_64 -> amd64), and put it in a directory on your PATH",
		head, names)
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
