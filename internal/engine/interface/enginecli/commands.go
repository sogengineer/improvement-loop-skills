//declscope:core

package enginecli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/record/application/record"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
)

// WHY: 書き手の口で読むと読めない行を寄せて記録が変わるので、状態と数字は読みだけの口を使う
type recordStore struct {
	port   record.RecordPort
	reader record.RecordReader
}

func flags(name string, stderr io.Writer) (*flag.FlagSet, *string) {
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	f.SetOutput(stderr)
	return f, f.String("config", "", "config.yaml の場所")
}

func Start(args []string, stdout, stderr io.Writer) int {
	f, config := flags("start", stderr)
	if f.Parse(args) != nil || *config == "" {
		say(stderr, "使い方: loopctl start --config <config.yaml>")
		return exitUsage
	}
	s, store, err := open(*config)
	if err != nil {
		return fail(stderr, err)
	}
	if err := begin(s, store, *config); err != nil {
		return fail(stderr, err)
	}
	say(stdout, fmt.Sprintf("ループを始めた（%d 周）。loopctl runner --config %s で回す", s.Rounds, *config))
	return exitOK
}

func begin(s settings.Settings, store recordStore, config string) error {
	if s.Rounds < 1 {
		return errors.New("rounds は1以上にする")
	}
	path := oslock.RunnerLock(s.Loop)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("ループのフォルダを作れない: %w", err)
	}
	// WHY: 2つのランナーが同時に始めると、先に始めたほうが、もう片方の書きかけの写しを読む
	lock, err := oslock.TryLock(path)
	if err != nil {
		return fmt.Errorf("このループを始められない: %w", err)
	}
	defer func() {
		_ = lock.Close() // WHY: 閉じられなくても、プロセスが終われば OS がロックを外す
	}()
	// WHY: 設定の写しの有無で見ると、写しを置いた直後に止まったループを、二度と始められない
	entries, err := store.reader.Entries()
	if err != nil {
		return err
	}
	if len(entries) > 0 {
		return errors.New("このループはもう始まっている（終わったループは、新しい reports-dir で始める）")
	}
	raw, err := os.ReadFile(config)
	if err == nil {
		err = os.WriteFile(settings.Pinned(s.Loop), raw, 0o600)
	}
	if err != nil {
		return fmt.Errorf("設定の写しを置けない: %w", err)
	}
	_, err = store.port.Append(domain.NewLoopStartedEntry(clock.Now(), "go-"+strconv.Itoa(recordfile.LineFormat), s.Digest, s.Rounds))
	return err
}

func Answer(args []string, stdout, stderr io.Writer) int {
	f, config := flags("answer", stderr)
	lane := f.String("lane", "", "答えるレーン（r<周>/<テーマ> ほか）")
	var a result.Answer
	f.StringVar(&a.Question, "question", "", "問いの id")
	f.StringVar(&a.Choice, "choice", "", "選んだ選択肢の id")
	f.StringVar(&a.Text, "text", "", "添える文（任意）")
	if f.Parse(args) != nil || *config == "" || *lane == "" || a.Question == "" || a.Choice == "" {
		say(stderr, "使い方: loopctl answer --config <config.yaml> --lane <レーン> --question <問い> --choice <選択肢> [--text <文>]")
		return exitUsage
	}
	_, store, err := open(*config)
	if err != nil {
		return fail(stderr, err)
	}
	entries, err := store.port.Entries()
	if err != nil {
		return fail(stderr, err)
	}
	rec, _ := domain.FoldRecord(entries)
	l := rec.Lane(*lane)
	if l.State() != domain.AwaitingAnswer {
		return fail(stderr, fmt.Errorf("レーン %s は %s で、答えを待っていない", *lane, l.State()))
	}
	if err := engine.CheckAnswer(entries, *lane, a); err != nil {
		return fail(stderr, err)
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return fail(stderr, err)
	}
	if _, err := store.port.Append(domain.NewAnsweredEntry(domain.NewStamp(clock.Now(), l.Round(), *lane, 0), string(raw))); err != nil {
		return fail(stderr, err)
	}
	say(stdout, "答えを記録した: "+*lane)
	return exitOK
}

var steerWhy = map[engine.SteerRefusal]string{
	engine.SteerUnknown:    "そのテーマが無い（スライスや周のレーンには送れない）",
	engine.SteerEmpty:      "文が空",
	engine.SteerLong:       "文が2,000字を超える",
	engine.SteerFull:       "このテーマにはもう20件届いている",
	engine.SteerPublishing: "PR の公開が走っている",
	engine.SteerClosed:     "テーマが閉じている（PR が出たか、やめた）か、人が PR の draft を外した",
	engine.SteerOldRunner:  "最後に起きたランナーが、追加の指定を知らない前の版。新しい版で起こし直してから送る",
}

func Steer(args []string, stdout, stderr io.Writer) int {
	f, config := flags("steer", stderr)
	lane := f.String("lane", "", "指定を足すテーマのレーン（r<周>/<テーマ>）")
	text := f.String("text", "", "追加の指定の文")
	if f.Parse(args) != nil || *config == "" || *lane == "" {
		say(stderr, "使い方: loopctl steer --config <config.yaml> --lane <レーン> --text <文>")
		return exitUsage
	}
	_, store, err := open(*config)
	if err != nil {
		return fail(stderr, err)
	}
	entries, err := store.port.Entries()
	if err != nil {
		return fail(stderr, err)
	}
	if why := engine.CheckSteer(entries, *lane, *text); why != "" {
		return fail(stderr, fmt.Errorf("追加の指定を送れない（%s）: %s", why, steerWhy[why]))
	}
	t, _ := progress.FoldWith(entries, engine.Readings).ThemeAt(*lane)
	if _, err := store.port.Append(domain.NewSteeredEntry(domain.NewStamp(clock.Now(), t.Round(), *lane, 0), *text)); err != nil {
		return fail(stderr, err)
	}
	say(stdout, "追加の指定を記録した: "+*lane)
	return exitOK
}

func Metrics(args []string, stdout, stderr io.Writer) int {
	f, config := flags("metrics", stderr)
	round := f.Int("round", 0, "周（既定は記録にある一番新しい周）")
	if f.Parse(args) != nil || *config == "" {
		say(stderr, "使い方: loopctl metrics --config <config.yaml> [--round <周>]")
		return exitUsage
	}
	s, store, err := open(*config)
	if err != nil {
		return fail(stderr, err)
	}
	entries, err := store.reader.Entries()
	if err != nil {
		return fail(stderr, err)
	}
	n := *round
	for _, e := range entries {
		if *round == 0 && e.Round() > n {
			n = e.Round()
		}
	}
	say(stdout, engine.FiguresTable(entries, max(n, 1), budgetLines(filepath.Clean(s.Project))))
	return exitOK
}
