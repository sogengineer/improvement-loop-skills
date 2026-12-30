// WHY: 聞けない・読めないのに空きとみなすと、居残りのいる worktree で次を起こすので、誤りを返す
package occupancy

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
)

const occupancyWait = 30 * time.Second

type occupancyLsof struct {
	uid    int
	ownPid int
}

func NewOccupancy() application.OccupancyPort {
	return occupancyLsof{uid: os.Getuid(), ownPid: os.Getpid()}
}

type occupancyRow struct {
	pid     int
	command string
	cwd     string
}

func (o occupancyLsof) Occupants(dirs []string) ([]string, error) {
	var roots []string
	for _, d := range dirs {
		if _, err := os.Stat(d); err == nil {
			roots = append(roots, d)
		}
	}
	if len(roots) == 0 {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), occupancyWait)
	defer cancel()
	cmd := bounded.GroupCommand(ctx, "lsof", "-a", "-d", "cwd", "-u", strconv.Itoa(o.uid), "-F", "pcn")
	cmd.Dir = "/"
	out, err := cmd.Output()
	var exit *exec.ExitError
	if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
		return nil, message.Errorf("lsof に聞けない: %w", "Cannot ask lsof: %w", err)
	}
	rows, unfinished := occupancyParse(string(out))
	if len(unfinished) > 0 {
		return nil, message.Errorf("lsof が今いる場所を返していないプロセスがある（読めていない）",
			"lsof did not return the current directory of some process (not read)")
	}
	return o.inside(rows, roots)
}

func (o occupancyLsof) inside(rows []occupancyRow, roots []string) ([]string, error) {
	seenSelf := false
	var found []string
	for _, row := range rows {
		if row.pid == o.ownPid {
			seenSelf = true
			continue
		}
		for _, root := range roots {
			in, err := occupancyUnder(row.cwd, root)
			if err != nil {
				return nil, err
			}
			if in {
				found = append(found, fmt.Sprintf("%d:%s", row.pid, row.command))
				break
			}
		}
	}
	if !seenSelf {
		return nil, message.Errorf("lsof の出力にランナー自身が見えない（読めていない）", "The runner itself is missing from the lsof output (not read)")
	}
	return found, nil
}

// WHY: lsof -F pcn の出力を pid ごとに読む。p が pid、c がコマンド名、n が今いる場所。n の行が揃わない pid は読めていない印
func occupancyParse(text string) ([]occupancyRow, []int) {
	var rows []occupancyRow
	var unfinished []int
	pid, command, got := -1, "", false
	closeRow := func() {
		if pid >= 0 && !got {
			unfinished = append(unfinished, pid)
		}
	}
	for _, line := range strings.Split(text, "\n") {
		if line == "" {
			continue
		}
		tag, body := line[0], line[1:]
		switch tag {
		case 'p':
			closeRow()
			n, err := strconv.Atoi(body)
			if err != nil {
				n = -1
			}
			pid, command, got = n, "", false
		case 'c':
			command = body
		case 'n':
			if pid >= 0 && filepath.IsAbs(body) {
				rows, got = append(rows, occupancyRow{pid: pid, command: command, cwd: body}), true
			}
		}
	}
	closeRow()
	return rows, unfinished
}

// WHY: 字の前方一致ではリンク越しの場所を見落とすので、親をたどって os.SameFile で比べる
func occupancyUnder(path, root string) (bool, error) {
	rootInfo, err := os.Stat(root)
	if err != nil {
		return false, message.Errorf("worktree を確かめられない: %w", "Cannot check the worktree: %w", err)
	}
	for here := filepath.Clean(path); ; here = filepath.Dir(here) {
		if info, err := os.Stat(here); err == nil && os.SameFile(info, rootInfo) {
			return true, nil
		}
		if filepath.Dir(here) == here {
			return false, nil
		}
	}
}
