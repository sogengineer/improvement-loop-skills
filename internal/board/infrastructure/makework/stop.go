//declscope:core

package makework

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
)

const (
	haltTries = 100
	haltStep  = 50 * time.Millisecond
	lsofLimit = 30 * time.Second
	lsofPath  = "/usr/sbin/lsof"
)

// WHY: 道具は別の組で動き親子の線も切れるので、作業の場所が中の物を止め、外の物は seal で締め出す
func halt(dir string) error {
	root, err := filepath.EvalSymlinks(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return message.Errorf("動画のフォルダを引けない: %w", "cannot resolve the video folder: %w", err)
	}
	for tried := 0; ; tried++ {
		pids, err := workingIn(root)
		if err != nil || len(pids) == 0 {
			return err
		}
		if tried == haltTries {
			return message.Errorf("動画のフォルダで働くプロセスが止まらない: %v", "processes in the video folder did not stop: %v", pids)
		}
		for _, pid := range pids {
			if p, err := os.FindProcess(pid); err == nil {
				_ = p.Kill() // WHY: もう居ないときの誤りは、次に引き直して確かめる
			}
		}
		clock.Sleep(haltStep)
	}
}

func workingIn(root string) ([]int, error) {
	lsof, err := exec.LookPath("lsof")
	if err != nil {
		lsof = lsofPath
	}
	ctx, cancel := context.WithTimeout(context.Background(), lsofLimit)
	defer cancel()
	cmd := bounded.Command(ctx, lsof, "-w", "-n", "-P", "-d", "cwd", "-F", "pn")
	// WHY: 中で起こすと lsof 自身が並び、いつまでも空にならない。字の組が無いと日本語の場所が崩れる
	cmd.Dir, cmd.Env = "/", append(os.Environ(), "LC_ALL=en_US.UTF-8")
	var out bytes.Buffer
	cmd.Stdout = &out
	// WHY: 読めないプロセスがあると終了コード1になるので、出力があれば読めたとする
	if err := cmd.Run(); err != nil && out.Len() == 0 {
		return nil, message.Errorf("プロセスの一覧を引けない: %w", "cannot list processes: %w", err)
	}
	var pids []int
	pid := 0
	for _, line := range strings.Split(out.String(), "\n") {
		switch {
		case strings.HasPrefix(line, "p"):
			pid, _ = strconv.Atoi(line[1:]) // WHY: 読めない番号は0になり、下で外れる
		case strings.HasPrefix(line, "n") && pid > 1 && pid != os.Getpid():
			if cwd := line[1:]; cwd == root || strings.HasPrefix(cwd, root+string(filepath.Separator)) {
				pids = append(pids, pid)
			}
		}
	}
	return slices.Compact(pids), nil
}
