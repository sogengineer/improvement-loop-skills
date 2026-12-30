//declscope:core

package engine

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

var languageJapanese = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}、。「」（）・]`)

func languageEngine(f *fakeFiles, l message.Language) *Engine {
	e := testEngine(f)
	e.opts.Language = l
	return e
}

type wayBack struct {
	decision domain.GateDecision
	next     domain.StepID
	task     string
}

func wayBackFrom(t *testing.T, l message.Language, refused string) wayBack {
	t.Helper()
	f := newFakeFiles()
	e := languageEngine(f, l)
	entries := []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "d", 1)}
	for i := 0; i < 20; i++ {
		tk := mustTickets(t, e, entries)[0]
		if tk.Run.Step() != domain.StepPublish {
			entries = runTicket(t, e, f, entries, tk, happy)
			continue
		}
		entries = runTicket(t, e, f, entries, tk, func(o shape.Order) shape.Outcome {
			out := happy(o)
			out.Result.Publish.Refused = refused
			return out
		})
		judged := entries[len(entries)-1].Decision()
		next := mustTickets(t, e, entries)[0]
		in := wrap.BriefInputs{Order: shape.Order{Round: next.Round, Lane: next.Lane, Theme: next.Run.Target().Theme(), Slice: next.Run.Target().Slice(), Step: next.Run.Step()}, Entries: entries}
		return wayBack{judged, next.Run.Step(), strings.Replace(task(in), refused, "<断り>", 1)}
	}
	t.Fatal("公開まで進まない")
	return wayBack{}
}

func TestAnEnglishLoopGoesBackTheSameWayFromItsOwnRecordsAndFromJapaneseOnes(t *testing.T) {
	for name, c := range map[string]struct{ ja, en string }{
		"衝突":       {wrap.ConflictRefusal + "a.go・b.go", wrap.ConflictRefusal + "a.go, b.go"},
		"CI":       {wrap.CIRefusal + "check\n落ちた", wrap.CIRefusal + "check\nfailed"},
		"PR の前の検査": {wrap.PrePublishRefusal + "pre: 落ちた", wrap.PrePublishRefusal + "pre: failed"},
	} {
		want := wayBackFrom(t, message.Japanese, c.ja)
		if want.decision != domain.GateBack || want.next != domain.StepImplement || !strings.Contains(want.task, "<断り>") {
			t.Fatalf("%s: 日本語のループが直しへ戻らない %+v", name, want)
		}
		for _, refused := range []string{c.en, c.ja} {
			if got := wayBackFrom(t, message.English, refused); got != want {
				t.Errorf("%s %q: %+v（日本語のループは %+v）", name, refused, got, want)
			}
		}
	}
}

func TestTheNotesAndErrorsOfTheEngineAreInTheLanguageOfTheLoop(t *testing.T) {
	for _, l := range []message.Language{message.Japanese, message.English} {
		f := newFakeFiles()
		e := languageEngine(f, l)
		entries := []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "d", 1)}
		tk := mustTickets(t, e, entries)[0]
		empty := runTicket(t, e, f, entries, tk, func(o shape.Order) shape.Outcome {
			return shape.Outcome{Lane: o.Lane, Token: o.Token, Step: o.Step, Reason: domain.ReplyRecorded}
		})
		redo := runTicket(t, e, f, entries, tk, func(o shape.Order) shape.Outcome {
			out := happy(o)
			out.Result = &result.Step{Intake: &result.Intake{}}
			return out
		})
		stamp := domain.NewStamp(f.now(), 1, "r1", 1)
		_, err := e.Record(context.Background(), append(entries, domain.NewIssuedEntry(stamp, tk.Run, stamp.At().Add(domain.Minute))), "r1", 1, "/none")
		if !errors.Is(err, ErrNoOutcome) {
			t.Fatalf("%s: 結果が無い誤りに届かない %v", l, err)
		}
		e.WithFollow(FollowOptions{Fetch: func(context.Context) error { return message.Errorf("取れない", "cannot fetch") }})
		for _, text := range []string{empty[len(empty)-1].Note(), redo[len(redo)-1].Note(), err.Error(), e.Follow(context.Background(), entries, 1).Notes[0]} {
			// WHY: 後ろに付く読み取りの詳細は偽の読み手の字で、エンジンが作る文ではない
			text = strings.TrimSuffix(text, "結果のファイルが無い")
			if text == "" || languageJapanese.MatchString(text) != (l == message.Japanese) {
				t.Errorf("%s の文: %q", l, text)
			}
		}
	}
}

func TestTheReasonAPullWasNotPublishedIsInTheLanguageOfTheLoop(t *testing.T) {
	run := domain.NewRun(domain.StepPublish, domain.NewTarget("t", ""), 1)
	entries := []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "d", 1),
		domain.NewIssuedEntry(domain.NewStamp(2, 1, "r1/t", 1), run, 100)}
	for want, r := range map[string]*result.Step{
		"公開できなかった: CI が終わらない: some checks have not finished": {Publish: &result.Publish{State: "draft", Head: "h", Refused: "CI が終わらない: some checks have not finished"}},
		"公開できなかった: 結果に PR の欄が無い":                             {},
	} {
		p := progress.FoldWith(entries, Readings)
		v := step.Judge(run, p, replyFacts(run, r, 1, p))
		if got := v.In(message.Japanese).Why(); got != want {
			t.Errorf("日本語の理由 %q（期待 %q）", got, want)
		}
		if got := v.In(message.English).Why(); !strings.HasPrefix(got, "Could not publish: ") || languageJapanese.MatchString(got) {
			t.Errorf("英語の理由 %q", got)
		}
	}
}

func TestTheReasonOfARunWithoutAReplyReachesTheRecord(t *testing.T) {
	f := newFakeFiles()
	e := languageEngine(f, message.English)
	entries := []domain.Entry{domain.NewLoopStartedEntry(1, "go-2", "d", 1)}
	got := runTicket(t, e, f, entries, mustTickets(t, e, entries)[0], func(o shape.Order) shape.Outcome {
		return shape.Outcome{Lane: o.Lane, Token: o.Token, Step: o.Step, Reason: domain.NoReply, Refusal: []string{"The agent failed: exit status 1"}}
	})
	if note := got[len(got)-1].Note(); note != "The agent failed: exit status 1" {
		t.Errorf("記録の note: %q", note)
	}
}

func TestTheTextTheEngineAddsToThePullBodyIsInTheLanguageOfTheLoop(t *testing.T) {
	entries := fallbackRows(SeatFallback, "fable", 1, "r1/t", 1, true)
	in := wrap.BriefInputs{Order: shape.Order{Round: 1, Theme: "t"}, Entries: entries}
	ja := pullBody(message.Japanese, in)
	want := "## そもそもこの PR は何か\n\n- 何を変えたか: なし\n- なぜ要るか: なし\n\n独立レビューは、使用量の上限のため代わりの席（fable）で取った回があります。このため独立性は「同モデル別セッション」の水準です。\n"
	if ja != want || pullBody("", in) != want {
		t.Errorf("日本語の本文が変わった: %q", ja)
	}
	if en := pullBody(message.English, in); !strings.HasPrefix(en, "## What this PR is about\n") || !strings.Contains(en, "fable") || languageJapanese.MatchString(en) {
		t.Errorf("英語の本文: %q", en)
	}
}
