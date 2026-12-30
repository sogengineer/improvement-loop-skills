//declscope:namespace world

package application_test

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
)

var worldJapanese = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}、。「」（）・]`)

func worldRounds(w *world, l message.Language, limits domain.Limits, rounds int) {
	ports := w.ports()
	ports.Language = l
	r := application.NewRunner(ports, limits.WithLanguage(l))
	if err := r.Start(context.Background(), false); err != nil {
		w.t.Fatal(err)
	}
	for i := 0; i < rounds; i++ {
		if _, err := r.Round(context.Background()); err != nil {
			w.t.Fatal(err)
		}
		w.now = w.now.Add(worldLease)
	}
}

// WHY: 替え玉の誤りは日本語の字しか持たないので、その字を抜いてからランナーの文の言語を見る
func worldWritten(w *world, l message.Language, note string, fromFake ...string) {
	for _, text := range fromFake {
		note = strings.ReplaceAll(note, text, "")
	}
	if note == "" || worldJapanese.MatchString(note) != (l == message.Japanese) {
		w.t.Fatalf("記録の文が %s のループの言語でない: %q", l, note)
	}
}

func TestPreflightRefusalIsWrittenInTheLoopLanguage(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		for _, l := range []message.Language{message.Japanese, message.English} {
			w := newWorld(t)
			w.denies = true
			worldRounds(w, l, worldLimits(), 1)
			worldWritten(w, l, w.rec.StallNote(), "権限で断られた（試験の断り）")
		}
	})
}

func TestEngineSilenceIsWrittenInTheLoopLanguage(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		for _, l := range []message.Language{message.Japanese, message.English} {
			w := newWorld(t)
			w.statusFails = true
			worldRounds(w, l, worldLimits(), 3)
			worldWritten(w, l, w.rec.StallNote(), "券を作れない（試験の誤り）")
		}
	})
}

func TestTheThemeLimitIsWrittenInTheLoopLanguage(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		for _, l := range []message.Language{message.Japanese, message.English} {
			w := newWorld(t)
			// WHY: 1つのレーンに寄せるとレーン単独の上限が先に当たり、テーマ全体の上限の文は書かれない
			for _, lane := range []string{"r1/t/a", "r1/t/b"} {
				stamp := domain.NewStamp(worldNow(w), 1, lane, 1)
				run := domain.NewRun(domain.StepDesign, domain.NewTarget("t", ""), 1)
				w.humanAppend(domain.NewIssuedEntry(stamp, run, worldNow(w).Add(worldSpan)))
				w.humanAppend(domain.NewReapedEntry(stamp, run, domain.NoReply, false).WithUsage(domain.NewMissingUsage("-")))
			}
			worldRounds(w, l, worldLimits().WithThemeTries(2), 1)
			written := 0
			for _, e := range w.entries {
				if e.Kind() == domain.EscalatedKind && strings.HasPrefix(e.Lane(), "r1/t/") {
					worldWritten(w, l, e.Note())
					written++
				}
			}
			if written == 0 {
				t.Fatalf("テーマ全体の上限の行が無い: %v", w.entries)
			}
		}
	})
}

func TestTheStoppedFollowingNoteStaysJapaneseInTheRecordOfAnEnglishLoop(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := newWorld(t)
		defer delete(worldFollows, w)
		stop := domain.NewEscalatedEntry(worldLoop(w), domain.RunTimeLimit, "", 0).WithNote(engine.FollowEndNote)
		worldFollows[w] = engine.Follow{Over: true, Entries: []domain.Entry{stop}}
		worldRounds(w, message.English, worldLimits(), 1)
		if w.rec.StallNote() != engine.FollowEndNote {
			t.Fatalf("記録の文が変わった: %q", w.rec.StallNote())
		}
	})
}
