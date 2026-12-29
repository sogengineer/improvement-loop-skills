//declscope:core

package runnercli

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
)

type statusLane struct {
	Lane         string     `json:"lane"`
	State        string     `json:"state"`
	Token        int64      `json:"token"`
	Open         bool       `json:"open"`
	Settled      bool       `json:"settled"`
	Tries        int        `json:"tries"`
	Total        int        `json:"total"`
	Rescheduled  int        `json:"rescheduled"`
	Done         int        `json:"done"`
	Answer       bool       `json:"answer"`
	Round        int        `json:"round"`
	Theme        string     `json:"theme"`
	LeaseUntil   *time.Time `json:"lease_until,omitempty"`
	WakeAt       *time.Time `json:"wake_at,omitempty"`
	Reason       string     `json:"reason"`
	LastEnd      string     `json:"last_end"`
	RanForMin    int64      `json:"ran_for_minutes"`
	Tokens       int64      `json:"tokens"`
	Instructions []string   `json:"instructions"`
}

type statusOutput struct {
	Halted          bool         `json:"halted"`
	Stall           string       `json:"stall"`
	StallReason     string       `json:"stall_reason"`
	StallNote       string       `json:"stall_note"`
	Denied          []string     `json:"denied_operations"`
	Format          int          `json:"format"`
	UnreadableLines int          `json:"unreadable_lines"`
	Lanes           []statusLane `json:"lanes"`
}

func status(l loop, stdout, stderr io.Writer) int {
	rec, err := l.record.Load()
	if err != nil {
		return fail(stderr, l.engine.Language, err)
	}
	// WHY: status.json の写しは記録の字のままにするので、言葉を替えるのは端末に出すここだけ
	view := statusOf(rec)
	view.StallNote = application.RunnerNote(view.StallNote, l.engine.Language)
	out, err := json.MarshalIndent(view, "", "  ")
	if err != nil {
		return fail(stderr, l.engine.Language, err)
	}
	say(stdout, string(out))
	return exitOK
}

func statusOf(rec domain.Record) statusOutput {
	view := statusOutput{Halted: rec.Halted(), Stall: string(rec.Stall()), StallReason: string(rec.StallReason()), StallNote: rec.StallNote(), Denied: append([]string{}, rec.DeniedOperations()...), Format: recordfile.LineFormat, UnreadableLines: rec.UnreadableLines(), Lanes: []statusLane{}}
	for _, name := range rec.Names() {
		x := rec.Lane(name)
		can := make([]string, 0, len(x.Instructions()))
		for _, i := range x.Instructions() {
			can = append(can, string(i))
		}
		view.Lanes = append(view.Lanes, statusLane{
			Lane: name, State: string(x.State()), Token: x.Token(), Open: x.Open(), Settled: x.Settled(), Tries: x.Tries(), Total: x.Total(),
			Rescheduled: x.Rescheduled(), Done: x.Done(), Answer: x.Answer(), Round: x.Round(), Theme: x.Theme(),
			LeaseUntil: clockTime(x.LeaseUntil()), WakeAt: clockTime(x.WakeAt()), Reason: statusReason(x), LastEnd: string(x.LastEnd()),
			RanForMin: int64(x.RanFor() / domain.Minute), Tokens: x.Tokens(), Instructions: can,
		})
	}
	return view
}

func statusReason(l domain.Lane) string {
	if l.Cause() != "" {
		return string(l.Cause())
	}
	return string(l.LastEnd())
}

const statusSnapshot = "status.json"

// WHY: 直に上書きすると読み手が書きかけの中身を読むので、別のファイルに書いて入れ替える
func snapshot(dir string) recordfile.RecordWatch {
	return func(rec domain.Record) {
		out, err := json.MarshalIndent(statusOf(rec), "", "  ")
		if err != nil {
			return
		}
		tmp := filepath.Join(dir, statusSnapshot+".tmp")
		if err := os.WriteFile(tmp, out, 0o600); err != nil {
			return // WHY: 写しは記録から作り直せる。書けなくても記録の行はもう書いたので、ランナーを止めない。次に書く行で写しが戻る
		}
		_ = os.Rename(tmp, filepath.Join(dir, statusSnapshot)) // WHY: 入れ替えられなくても、次に書く行で写しが戻る
	}
}
