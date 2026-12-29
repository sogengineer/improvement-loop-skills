//declscope:core

package finish

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/distribution/application"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
)

const (
	scriptName = "loopctl-setup"
	checkLimit = 30 * time.Second
	needed     = 3
)

var errNoScript = message.Errorf("この loopctl はソースから組んだ物。plugins/improvement-loop-guards/bin/install を流す",
	"This loopctl was built from source. Run plugins/improvement-loop-guards/bin/install instead.")

type finisher struct {
	script      string
	in          io.Reader
	out, errOut io.Writer
}

func NewFinisher(self string, in io.Reader, out, errOut io.Writer) application.Finisher {
	return finisher{script: filepath.Join(filepath.Dir(self), scriptName), in: in, out: out, errOut: errOut}
}

func (f finisher) Needed(l message.Language) (bool, error) {
	if _, err := os.Stat(f.script); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), checkLimit)
	defer cancel()
	cmd := bounded.Command(ctx, f.script, "--lang="+string(l), "--check")
	var said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &said, &said
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return false, nil
	case errors.As(err, &exit) && exit.ExitCode() == needed:
		return true, nil
	}
	return false, message.Errorf("仕上げが要るかを確かめられない。loopctl setup を流して原因を見る: %w: %s",
		"Cannot tell whether setup is needed. Run loopctl setup to see why: %w: %s", err, strings.TrimSpace(said.String()))
}

// WHY: 仕上げはプラグインの取り込みで長くかかりうるので、時間を区切らない
func (f finisher) Finish(l message.Language) error {
	if _, err := os.Stat(f.script); errors.Is(err, fs.ErrNotExist) {
		return errNoScript
	}
	cmd := bounded.Command(context.Background(), f.script, "--lang="+string(l))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = f.in, f.out, f.errOut
	if err := cmd.Run(); err != nil {
		return message.Errorf("仕上げが失敗した。上に出た原因を直してから、もう一度流す: %w",
			"Setup failed. Fix the cause shown above, then run it again: %w", err)
	}
	return nil
}
