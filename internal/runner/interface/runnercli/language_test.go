//declscope:core

package runnercli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/clock"
)

func TestStatusTranslatesTheStoppedFollowingNoteButTheRecordKeepsIt(t *testing.T) {
	l, err := openLoop(t.TempDir(), clock.NewClock())
	if err != nil {
		t.Fatal(err)
	}
	l.engine.Language = message.English
	stop := domain.NewEscalatedEntry(domain.NewStamp(l.clock.Now(), 1, "", 0), domain.RunTimeLimit, "", 0).WithNote(engine.FollowEndNote)
	if _, err := l.record.Append(stop); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := status(l, &out, &errOut); code != exitOK || !strings.Contains(out.String(), engine.NoteIn(engine.FollowEndNote, message.English)) {
		t.Fatalf("端末の文が英語でない %d %s %s", code, out.String(), errOut.String())
	}
	if rec, err := l.record.Load(); err != nil || rec.StallNote() != engine.FollowEndNote {
		t.Fatalf("記録の文が変わった: %q %v", rec.StallNote(), err)
	}
}
