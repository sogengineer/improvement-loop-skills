//declscope:core

package worktree

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
)

// WHY: 応えないディスクで返らないと、リースが切れるまで待って試行を1回失う
const spaceLimit = 10 * time.Second

var spaceFree = regexp.MustCompile(`\s(\d+)\s+\d+%\s+/`)

// WHY: まだ無い場所を df に渡すと誤りになるので、在る一番近い親で測る
func (g *git) FreeSpace(ctx context.Context, dir string) (free int64, err error) {
	defer func() {
		if err != nil {
			_, _ = fmt.Fprintln(os.Stderr, message.FromError(err).In(g.language)) // WHY: 問いの文には訳を出さないので、ここに残さないと直せない
		}
	}()
	for _, err := os.Stat(dir); os.IsNotExist(err) && dir != filepath.Dir(dir); _, err = os.Stat(dir) {
		dir = filepath.Dir(dir)
	}
	ctx, cancel := context.WithTimeout(ctx, spaceLimit)
	defer cancel()
	out, err := bounded.Command(ctx, "df", "-Pk", dir).Output()
	if err != nil {
		return 0, message.Errorf("df で空きを測れない: %w", "Cannot measure the free space with df: %w", err)
	}
	return parseSpace(string(out))
}

func parseSpace(out string) (int64, error) {
	found := spaceFree.FindStringSubmatch(out)
	if found == nil {
		return 0, message.Errorf("df の出力から空きを読めない: %q", "Cannot read the free space from the output of df: %q", out)
	}
	blocks, err := strconv.ParseInt(found[1], 10, 64)
	if err != nil || blocks > math.MaxInt64/1024 {
		return 0, message.Errorf("df の空きの値 %s を読めない", "Cannot read the free space value %s from df", found[1])
	}
	return blocks * 1024, nil
}
