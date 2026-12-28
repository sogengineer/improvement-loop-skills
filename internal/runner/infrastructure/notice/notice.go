// WHY: 問いの文はエージェントが書くので、シェルや引数に混ぜるとコマンドに読まれうる
package notice

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
)

type command struct {
	words []string
	loop  string
}

// WHY: 前からの通知の設定が {title}・{message}・{url} を使うので、置き換えをやめると字のまま渡る
func New(words []string, loop string) application.NoticePort {
	return command{words: words, loop: loop}
}

func (c command) Notify(t application.Turn) error {
	if len(c.words) == 0 {
		return nil
	}
	kind, label := "escalation", "エスカレーション"
	if t.Question {
		kind, label = "question", "問い"
	}
	fill := strings.NewReplacer("{title}", "改善ループ", "{message}", "あなたの対応待ち（"+label+"）・"+c.loop, "{url}", "")
	argv := make([]string, len(c.words))
	for i, w := range c.words {
		argv[i] = fill.Replace(w)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := bounded.GroupCommand(ctx, argv[0], argv[1:]...)
	cmd.Env = append(os.Environ(), "LOOP_TURN_LOOP="+c.loop, "LOOP_TURN_KIND="+kind, "LOOP_TURN_LANE="+t.Lane, "LOOP_TURN_TEXT="+t.Text)
	cmd.Stdin = strings.NewReader(t.Text + "\n")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", errors.Join(err, ctx.Err()), strings.TrimSpace(string(out)))
	}
	return nil
}
