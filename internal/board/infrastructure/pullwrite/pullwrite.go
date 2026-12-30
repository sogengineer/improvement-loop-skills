//declscope:core

// WHY: 書く命令をここに分ける。boardcli がこれを取り込むと、ブラウザ版から GitHub へ書けるようになる
package pullwrite

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/board/application/pullflow"
	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/source"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/publish"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	askLimit   = 15 * time.Second
	mergeLimit = 60 * time.Second
	patchRetry = 10 * domain.Minute
)

var commitID = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

var errArgument = message.Errorf("gh に渡せない形の引数", "Arguments that can't be passed to gh")

type writer struct {
	read    *source.GitHub
	log     io.Writer
	said    message.Language
	mu      sync.Mutex
	patches map[string]keptPatch
}

// WHY: 読む口と同じ source.GitHub を渡す。分けると、聞き直した値が画面の控えに反映されない
func New(read *source.GitHub, log io.Writer, said ...message.Language) pullflow.GitHub {
	g := &writer{read: read, log: log}
	if len(said) > 0 {
		g.said = said[0]
	}
	return g
}

func (g *writer) Fresh(repo string, number int) (boardview.Pull, bool) {
	return g.read.Fresh(repo, number)
}

type keptPatch struct {
	id    string
	until domain.Instant
}

// WHY: - で始まる字は別の引数に、.. は別の比べになる
func validBase(base string) bool {
	return base != "" && !strings.HasPrefix(base, "-") && !strings.Contains(base, "..") &&
		!strings.ContainsFunc(base, func(r rune) bool { return r <= ' ' || r == 0x7f })
}

func (g *writer) say(err error) {
	var gh commandError
	// WHY: 欄に埋めた文の組は外からたどれないので、組そのものを出さないと日本語のままになる
	if errors.As(err, &gh) {
		err = gh.error
	}
	_, _ = fmt.Fprintln(g.log, message.FromError(err).In(g.said)) // WHY: 書けないときは知らせる先が無い
}

// WHY: gh が断ったかは標準エラーの字にしか出ないので、誤りの文とは別の欄で持つ
type commandError struct {
	error
	said string
}

func run(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	cmd := bounded.Command(ctx, name, args...)
	// WHY: 通信の記録には PR の題が載り、断られたかの見分けを誤らせる。空にすれば DEBUG があっても出ない
	cmd.Env = append(os.Environ(), "GH_DEBUG=")
	var out, errOut bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(stdin), &out, &errOut
	if err := cmd.Run(); err != nil {
		// WHY: 改行を残すと、ログの1件が何行にも割れる
		said := strings.Join(strings.Fields(errOut.String()), " ")
		return nil, commandError{message.Errorf("%s %s が落ちた: %w: %s", "%s %s failed: %w: %s", name, strings.Join(args, " "), err, said), said}
	}
	return out.Bytes(), nil
}

func (g *writer) write(limit time.Duration, valid bool, args ...string) error {
	err := errArgument
	if valid {
		ctx, cancel := context.WithTimeout(context.Background(), limit)
		defer cancel()
		_, err = run(ctx, nil, "gh", args...)
	}
	if err != nil {
		g.say(err)
	}
	return err
}

// WHY: --admin・--auto を付けると、守りを飛び越すか、確かめた時より後の中身が入る
func (g *writer) Merge(repo string, number int, head string) error {
	return told(g.write(mergeLimit, number > 0 && source.ValidRepo(repo) && commitID.MatchString(head),
		"pr", "merge", strconv.Itoa(number), "-R", repo, "--merge", "--match-head-commit", head))
}

// WHY: 迷う返事は包まない。包まなければ後ろの PR が止まるだけで、後から入る PR を断られたと言わない
func told(err error) error {
	var gh commandError
	if !errors.As(err, &gh) || strings.Contains(gh.said, "Something went wrong") ||
		!strings.Contains(gh.said, "is not mergeable") && !strings.Contains(gh.said, "(mergePullRequest)") {
		return err
	}
	return fmt.Errorf("%w: %w", pullflow.ErrRefused, err)
}

func (g *writer) SetDraft(repo string, number int, draft bool) error {
	args := []string{"pr", "ready", strconv.Itoa(number), "-R", repo}
	if draft {
		args = append(args, "--undo")
	}
	return g.write(askLimit, number > 0 && source.ValidRepo(repo), args...)
}

func (g *writer) Checks(repo, head string) (pulls.Checks, bool) {
	if !source.ValidRepo(repo) || !commitID.MatchString(head) {
		return "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), askLimit)
	defer cancel()
	ci, err := publish.NewPublisher("gh", "", "", "", append(os.Environ(), "GH_REPO="+repo)).CI(ctx, head)
	if err != nil {
		g.say(err)
		return "", false
	}
	failed, pending := ci.Outcome()
	switch {
	case len(failed) > 0:
		return pulls.ChecksFailed, true
	case pending:
		return pulls.ChecksRunning, true
	case len(ci.Checks)+len(ci.Runs) == 0:
		return pulls.ChecksNone, true
	}
	return pulls.ChecksPassed, true
}

// WHY: gh を待つ間に鍵を握ると、1本の遅い比べがほかの PR の読みを全部止める
func (g *writer) Patch(repo, base, head string) string {
	if !source.ValidRepo(repo) || !validBase(base) || !commitID.MatchString(head) {
		return ""
	}
	key := repo + " " + base + " " + head
	g.mu.Lock()
	kept, has := g.patches[key]
	g.mu.Unlock()
	if has && (kept.id != "" || clock.Now() < kept.until) {
		return kept.id
	}
	id := g.askPatch(repo, base, head)
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.patches == nil {
		g.patches = map[string]keptPatch{}
	}
	if id == "" {
		id = g.patches[key].id
	}
	g.patches[key] = keptPatch{id: id, until: clock.Now().Add(patchRetry)}
	return id
}

// WHY: --stable は空白だけの変更を見落とす。コミットを名指すので、読んだ後の push の中身を取らない
func (g *writer) askPatch(repo, base, head string) string {
	ctx, cancel := context.WithTimeout(context.Background(), askLimit)
	defer cancel()
	diff, err := run(ctx, nil, "gh", "api", "-H", "Accept: application/vnd.github.diff",
		"repos/"+repo+"/compare/"+url.PathEscape(base)+"..."+head)
	var out []byte
	if err == nil {
		out, err = run(ctx, diff, "git", "patch-id", "--verbatim")
	}
	if err != nil {
		g.say(err)
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	words := strings.Fields(lines[0])
	if len(lines) != 1 || len(words) == 0 {
		return ""
	}
	return words[0]
}
