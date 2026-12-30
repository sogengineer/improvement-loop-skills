//declscope:core

package enginecli

import (
	"encoding/json"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/settings"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/infrastructure/locale"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/interface/terminal"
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

// WHY: 機械の言語を調べると Mac では外のコマンドを起こすので、説明は出すときにだけ入れる
func flags(name string, stderr io.Writer, usages map[string]message.Text) (*flag.FlagSet, *string) {
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	f.SetOutput(stderr)
	f.Usage = func() {
		l := locale.Detect()
		f.VisitAll(func(one *flag.Flag) {
			one.Usage = usages[one.Name].In(l)
			if one.Name == "config" {
				one.Usage = message.New("config.yaml の場所", "path to config.yaml").In(l)
			}
		})
		say(stderr, "Usage of "+name+":")
		f.PrintDefaults()
	}
	return f, f.String("config", "", "")
}

// WHY: 引数の誤りは設定を読む前に分かるので、ループの言語ではなく機械の言語で出す
func misused(stderr io.Writer, text message.Text) int {
	terminal.New(nil, stderr, locale.Detect()).Warn(text)
	return exitUsage
}

func unread(stderr io.Writer, err error) int {
	return fail(terminal.New(nil, stderr, locale.Detect()), err)
}

func Start(args []string, stdout, stderr io.Writer) int {
	f, config := flags("start", stderr, nil)
	if f.Parse(args) != nil || *config == "" {
		return misused(stderr, message.New("使い方: loopctl start --config <config.yaml>", "Usage: loopctl start --config <config.yaml>"))
	}
	s, store, err := open(*config)
	if err != nil {
		return unread(stderr, err)
	}
	if err := begin(s, store, *config); err != nil {
		return fail(terminal.New(stdout, stderr, Spoken(s)), err)
	}
	terminal.New(stdout, stderr, Spoken(s)).Say(message.New("ループを始めた（%d 周）。loopctl runner --config %s で回す",
		"Started the loop (rounds: %d). Run it with loopctl runner --config %s", s.Rounds, *config))
	return exitOK
}

func begin(s settings.Settings, store recordStore, config string) error {
	if s.Rounds < 1 {
		return message.Errorf("rounds は1以上にする", "rounds must be 1 or more")
	}
	path := oslock.RunnerLock(s.Loop)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return message.Errorf("ループのフォルダを作れない: %w", "Cannot create the loop folder: %w", err)
	}
	// WHY: 2つのランナーが同時に始めると、先に始めたほうが、もう片方の書きかけの写しを読む
	lock, err := oslock.TryLock(path)
	if err != nil {
		return message.Errorf("このループを始められない: %w", "Cannot start this loop: %w", err)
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
		return message.Errorf("このループはもう始まっている（終わったループは、新しい reports-dir で始める）",
			"This loop has already started (after a loop finishes, start with a new reports-dir)")
	}
	raw, err := os.ReadFile(config)
	if err == nil {
		err = os.WriteFile(settings.Pinned(s.Loop), raw, 0o600)
	}
	if err != nil {
		return message.Errorf("設定の写しを置けない: %w", "Cannot write the settings copy: %w", err)
	}
	_, err = store.port.Append(domain.NewLoopStartedEntry(clock.Now(), "go-"+strconv.Itoa(recordfile.LineFormat), s.Digest, s.Rounds))
	return err
}

func Answer(args []string, stdout, stderr io.Writer) int {
	f, config := flags("answer", stderr, map[string]message.Text{
		"lane":     message.New("答えるレーン（r<周>/<テーマ> ほか）", "lane to answer (r<round>/<theme> and others)"),
		"question": message.New("問いの id", "question id"),
		"choice":   message.New("選んだ選択肢の id", "id of the chosen choice"),
		"text":     message.New("添える文（任意）", "text to attach (optional)"),
	})
	lane := f.String("lane", "", "")
	var a result.Answer
	f.StringVar(&a.Question, "question", "", "")
	f.StringVar(&a.Choice, "choice", "", "")
	f.StringVar(&a.Text, "text", "", "")
	if f.Parse(args) != nil || *config == "" || *lane == "" || a.Question == "" || a.Choice == "" {
		return misused(stderr, message.New(
			"使い方: loopctl answer --config <config.yaml> --lane <レーン> --question <問い> --choice <選択肢> [--text <文>]",
			"Usage: loopctl answer --config <config.yaml> --lane <lane> --question <question> --choice <choice> [--text <text>]"))
	}
	s, store, err := open(*config)
	if err != nil {
		return unread(stderr, err)
	}
	return recordAnswer(store, *lane, a, Spoken(s), stdout, stderr)
}

// WHY: 記録を扱う関数から機械の言語の調べに届くと、記録の処理の中で外のコマンドを起こす形になる
func recordAnswer(store recordStore, lane string, a result.Answer, language message.Language, stdout, stderr io.Writer) int {
	term := terminal.New(stdout, stderr, language)
	entries, err := store.port.Entries()
	if err != nil {
		return fail(term, err)
	}
	rec, _ := domain.FoldRecord(entries)
	l := rec.Lane(lane)
	if l.State() != domain.AwaitingAnswer {
		return fail(term, message.Errorf("レーン %s は %s で、答えを待っていない", "Lane %s is %s and is not awaiting an answer", lane, l.State()))
	}
	if err := engine.CheckAnswer(entries, lane, a, language); err != nil {
		return fail(term, err)
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return fail(term, err)
	}
	if _, err := store.port.Append(domain.NewAnsweredEntry(domain.NewStamp(clock.Now(), l.Round(), lane, 0), string(raw))); err != nil {
		return fail(term, err)
	}
	term.Say(message.New("答えを記録した: %s", "Recorded the answer: %s", lane))
	return exitOK
}

var steerReasons = map[engine.SteerRefusal]message.Text{
	engine.SteerUnknown: message.New("そのテーマが無い（スライスや周のレーンには送れない）",
		"there is no such theme (slice lanes and round lanes cannot receive it)"),
	engine.SteerEmpty:      message.New("文が空", "the text is empty"),
	engine.SteerLong:       message.New("文が2,000字を超える", "the text is longer than 2,000 characters"),
	engine.SteerFull:       message.New("このテーマにはもう20件届いている", "this theme has already received 20"),
	engine.SteerPublishing: message.New("PR の公開が走っている", "the PR is being published"),
	engine.SteerClosed: message.New("テーマが閉じている（PR が出たか、やめた）か、人が PR の draft を外した",
		"the theme is closed (its PR is out, or it was abandoned), or a person took the PR out of draft"),
	engine.SteerOldRunner: message.New("最後に起きたランナーが、追加の指定を知らない前の版。新しい版で起こし直してから送る",
		"the last runner that started is an older version that does not know steering; restart it with the new version, then send"),
}

// WHY: 理由の抜けを見る試験が字で引くので、日本語の表を組から作る
var steerWhy = japaneseReasons()

func japaneseReasons() map[engine.SteerRefusal]string {
	out := map[engine.SteerRefusal]string{}
	for why, text := range steerReasons {
		out[why] = text.In(message.Japanese)
	}
	return out
}

func Steer(args []string, stdout, stderr io.Writer) int {
	f, config := flags("steer", stderr, map[string]message.Text{
		"lane": message.New("指定を足すテーマのレーン（r<周>/<テーマ>）", "theme lane to add steering to (r<round>/<theme>)"),
		"text": message.New("追加の指定の文", "steering text"),
	})
	lane := f.String("lane", "", "")
	text := f.String("text", "", "")
	if f.Parse(args) != nil || *config == "" || *lane == "" {
		return misused(stderr, message.New("使い方: loopctl steer --config <config.yaml> --lane <レーン> --text <文>",
			"Usage: loopctl steer --config <config.yaml> --lane <lane> --text <text>"))
	}
	s, store, err := open(*config)
	if err != nil {
		return unread(stderr, err)
	}
	return recordSteering(store, *lane, *text, terminal.New(stdout, stderr, Spoken(s)))
}

func recordSteering(store recordStore, lane, text string, term terminal.Terminal) int {
	entries, err := store.port.Entries()
	if err != nil {
		return fail(term, err)
	}
	if why := engine.CheckSteer(entries, lane, text); why != "" {
		return fail(term, message.Errorf("追加の指定を送れない（%s）: %s", "Cannot send the steering (%s): %s", why, steerReasons[why]))
	}
	t, _ := progress.FoldWith(entries, engine.Readings).ThemeAt(lane)
	if _, err := store.port.Append(domain.NewSteeredEntry(domain.NewStamp(clock.Now(), t.Round(), lane, 0), text)); err != nil {
		return fail(term, err)
	}
	term.Say(message.New("追加の指定を記録した: %s", "Recorded the steering: %s", lane))
	return exitOK
}

func Metrics(args []string, stdout, stderr io.Writer) int {
	f, config := flags("metrics", stderr, map[string]message.Text{
		"round": message.New("周（既定は記録にある一番新しい周）", "round (default: the newest round in the record)"),
	})
	round := f.Int("round", 0, "")
	if f.Parse(args) != nil || *config == "" {
		return misused(stderr, message.New("使い方: loopctl metrics --config <config.yaml> [--round <周>]",
			"Usage: loopctl metrics --config <config.yaml> [--round <round>]"))
	}
	s, store, err := open(*config)
	if err != nil {
		return unread(stderr, err)
	}
	return showFigures(store, *round, filepath.Clean(s.Project), Spoken(s), stdout, stderr)
}

func showFigures(store recordStore, round int, project string, language message.Language, stdout, stderr io.Writer) int {
	entries, err := store.reader.Entries()
	if err != nil {
		return fail(terminal.New(stdout, stderr, language), err)
	}
	n := round
	for _, e := range entries {
		if round == 0 && e.Round() > n {
			n = e.Round()
		}
	}
	say(stdout, engine.FiguresTableIn(entries, max(n, 1), budgetLines(project, language), language))
	return exitOK
}
