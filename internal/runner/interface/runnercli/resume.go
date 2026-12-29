//declscope:namespace resume

package runnercli

import (
	"flag"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/launch"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/launchd"
)

// WHY: Board はこの値で「記録はしたが起きない」を見分けるので、ほかの失敗と同じ値にしない
const ExitResumeNotStarted = 21

const (
	resumeSettle = 3 * time.Second
	resumeLimit  = 10 * time.Second
	resumeLook   = 200 * time.Millisecond
)

var errResumeFinished = message.Errorf("終わったループは再開しない（新しい reports-dir で始める）",
	"A finished loop is not resumed (start with a new reports-dir)")

//declscope:shared
func resume(l loop, sleep func(time.Duration) error, start func() error, stderr io.Writer) int {
	held := func() bool { return oslock.Held(oslock.RunnerLock(filepath.Dir(l.dir))) }
	spoken := l.engine.Language
	needed, err := resumeMark(l, held())
	if err != nil {
		return fail(stderr, spoken, err)
	}
	if !needed {
		return exitOK
	}
	// WHY: ちょうど終わりかけのランナーは再開の行を読まないので、ロックが外れるかを見直す
	if held() {
		if err := sleep(resumeSettle); err != nil {
			return fail(stderr, spoken, err)
		}
	}
	if held() {
		return exitOK
	}
	if err := start(); err != nil {
		say(stderr, message.FromError(err).In(spoken))
		return ExitResumeNotStarted
	}
	for waited := time.Duration(0); waited < resumeLimit; waited += resumeLook {
		if held() {
			return exitOK
		}
		if err := sleep(resumeLook); err != nil {
			return fail(stderr, spoken, err)
		}
	}
	say(stderr, message.New("ランナーが %s のうちに起きない。%s の下のログを見る",
		"The runner did not start within %s. See the logs under %s", resumeLimit, l.dir).In(spoken))
	return ExitResumeNotStarted
}

func resumeMark(l loop, held bool) (bool, error) {
	entries, err := l.record.Entries()
	if err != nil {
		return false, err
	}
	if application.RunnerLoopFinished(entries) {
		return false, errResumeFinished
	}
	if rec, _ := domain.FoldRecord(entries); held && !rec.Halted() && rec.Stall() == "" {
		return false, nil
	}
	_, err = l.record.Append(domain.NewBootedEntry(l.clock.Now(), true))
	return true, err
}

// WHY: 切り離す起動は引数で受ける。試験で直に呼ぶと、試験の実行ファイルが自分を起こし続ける
//
//declscope:shared
func resumeStart(o options, l loop, detach func(exe string, args []string, outPath string) error) error {
	config, err := filepath.Abs(o.config)
	if err != nil {
		return message.Errorf("%s の場所を引けない: %w", "Cannot resolve the path of %s: %w", o.config, err)
	}
	svc, err := serviceLaunchd()
	if err != nil {
		return err
	}
	if label := launchd.Label(config); svc.Registered(label) {
		return svc.Kick(label)
	}
	self, err := os.Executable()
	if err != nil {
		return message.Errorf("自分の実行ファイルの場所を引けない: %w", "Cannot locate this executable: %w", err)
	}
	args := append([]string{"runner", "--config", config}, resumeLimits(launch.Kept(filepath.Dir(l.dir)))...)
	return detach(self, args, filepath.Join(l.dir, "runner.out"))
}

// WHY: 控えは書き換えられうるので、上限の設定だけの読み手に通し、読んだ値から引数を組み直す
func resumeLimits(kept []string) []string {
	flags := flag.NewFlagSet("limits", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var f limitFlags
	f.register(flags)
	if len(kept) == 0 || flags.Parse(kept) != nil || flags.NArg() > 0 {
		return nil
	}
	return f.args()
}
