//declscope:namespace service

package runnercli

import (
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/binary"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/launchd"
)

var serviceActions = []string{"plist", "install", "uninstall"}

//declscope:shared
func serviceAction(o options) error {
	if len(o.rest) == 1 {
		for _, a := range serviceActions {
			if o.rest[0] == a {
				return nil
			}
		}
	}
	return message.Errorf("service には plist・install・uninstall のどれか1つを書く", "service takes one of plist, install or uninstall")
}

// WHY: 起動の引数には絶対パスと上限の設定をそのまま書く。PATH は今の環境を写す（launchd の素の PATH には claude・gh が無い）
//
//declscope:shared
func service(o options, l loop, stdout, stderr io.Writer) int {
	spoken := l.engine.Language
	spec, err := serviceSpec(o, l)
	if err != nil {
		return fail(stderr, spoken, err)
	}
	if o.rest[0] == "plist" {
		say(stdout, string(launchd.Plist(spec)))
		return exitOK
	}
	if runtime.GOOS != "darwin" {
		say(stderr, message.New("OS への登録は macOS の launchd だけ。ほかの OS では service plist の中身を参考に、OS の仕組みで起こし直すように登録する",
			"Only macOS launchd registration is supported. On other OSes, use the service plist output as a reference "+
				"and register a restart with the OS facility").In(spoken))
		return exitError
	}
	svc, err := serviceLaunchd()
	if err != nil {
		return fail(stderr, spoken, err)
	}
	if o.rest[0] == "uninstall" {
		if err := svc.Uninstall(spec.Label); err != nil {
			return fail(stderr, spoken, err)
		}
		say(stdout, message.New("外した: %s", "Removed: %s", spec.Label).In(spoken))
		return exitOK
	}
	if err := binary.KeepFormat(runFormats(l), spec.Program, recordfile.LineFormat); err != nil {
		say(stderr, message.New("この形の版の実行ファイルを残せなかった: %v", "Could not keep the executable for this format version: %v", err).In(spoken))
	}
	path, err := svc.Install(spec)
	if err != nil {
		return fail(stderr, spoken, err)
	}
	say(stdout, message.New("入れた: %s", "Installed: %s", path).In(spoken))
	return exitOK
}

//declscope:shared
func serviceLaunchd() (launchd.Service, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return launchd.Service{}, message.Errorf("ホームの場所を引けない: %w", "Cannot locate the home directory: %w", err)
	}
	return launchd.NewService(filepath.Join(home, "Library", "LaunchAgents"), "launchctl", os.Getuid()), nil
}

func serviceSpec(o options, l loop) (launchd.Spec, error) {
	bin := o.bin
	if bin == "" {
		self, err := os.Executable()
		if err != nil {
			return launchd.Spec{}, message.Errorf("自分の実行ファイルの場所を引けない: %w", "Cannot locate this executable: %w", err)
		}
		bin = self
	}
	var abs [2]string
	for i, p := range []string{bin, o.config} {
		a, err := filepath.Abs(p)
		if err != nil {
			return launchd.Spec{}, message.Errorf("%s の場所を引けない: %w", "Cannot resolve the path of %s: %w", p, err)
		}
		abs[i] = a
	}
	args := append([]string{"runner", "--config", abs[1]}, o.limits.args()...)
	return launchd.Spec{Label: launchd.Label(abs[1]), Program: abs[0], Args: args, LogPath: filepath.Join(l.dir, "launchd.out"),
		Env: map[string]string{"PATH": os.Getenv("PATH")}}, nil
}
