//go:build unix

//declscope:namespace store

package recordfile_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/record/application/record"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
)

var storeAt = domain.Instant(time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC).UnixMilli())

func storeNow() domain.Instant {
	return storeAt
}

type storeModel struct {
	entries []domain.Entry
}

func (m *storeModel) state() domain.Record {
	rec, _ := domain.FoldRecord(m.entries)
	return rec
}

func (m *storeModel) add(e domain.Entry) error {
	if _, err := m.state().Apply(e); err != nil {
		return err
	}
	m.entries = append(m.entries, e)
	return nil
}

func TestRecordFileMatchesTheModel(t *testing.T) {
	dir, runs := t.TempDir(), 0
	rapid.Check(t, func(r *rapid.T) {
		runs++
		path := filepath.Join(dir, fmt.Sprintf("record-%d.jsonl", runs))
		model := &storeModel{}
		store := recordfile.NewRecordFile(path, storeNow, nil)
		for i := rapid.IntRange(1, 40).Draw(r, "lines"); i > 0; i-- {
			e := storeEntry(r, model.state())
			wantErr := model.add(e)
			if _, err := store.Append(e); (err == nil) != (wantErr == nil) {
				r.Fatalf("見本と受け付けが食い違う: %s（見本 %v・ファイル %v）", e.Kind(), wantErr, err)
			}
		}
		want, wantEntries := model.state(), model.entries
		reloaded, err := recordfile.NewRecordFile(path, storeNow, nil).Load()
		if err != nil || fmt.Sprint(reloaded) != fmt.Sprint(want) {
			r.Fatalf("読み直した記録が、見本の状態と違う: %v", err)
		}
		for _, reader := range []record.RecordReader{store, recordfile.NewRecordReader(path)} {
			got, err := reader.Entries()
			if err != nil || fmt.Sprint(got) != fmt.Sprint(wantEntries) {
				r.Fatalf("読めた行の並びが見本と違う: %v", err)
			}
		}
	})
}

func storeEntry(t *rapid.T, rec domain.Record) domain.Entry {
	token := rec.Lane("r1/a").Token() + int64(rapid.IntRange(0, 1).Draw(t, "token_offset"))
	stamp := domain.NewStamp(storeAt, 1, "r1/a", token)
	run := domain.NewRun(domain.StepDesign, domain.NewTarget("a", ""), 1)
	switch rapid.IntRange(0, 6).Draw(t, "kind") {
	case 0:
		return domain.NewIssuedEntry(stamp, run, storeAt.Add(domain.Hour)).WithSeat("sonnet", "").WithPlace("/wt/a", []string{"/wt/a"})
	case 1:
		return domain.NewSpawnedEntry(stamp, domain.NewGroup(7, "Sat Dec 19 00:00:00 2026"))
	case 2:
		return domain.NewDeferredEntry(stamp, run, domain.UsageLimit, storeAt.Add(domain.Hour)).WithSeat("sonnet", "").WithUsage(domain.NewUsage(1, 2, 3))
	case 3:
		end, _ := domain.NewJudgedEntry(stamp, run, rapid.SampledFrom(domain.GateDecisions()).Draw(t, "decision"), rapid.Bool().Draw(t, "closes"), `{"design":{}}`) // WHY: 表の通過判定の値だけを引くので誤りを返さない
		return end.WithUsage(domain.NewMissingUsage("エージェントを起こしていない"))
	case 4:
		return domain.NewBootedEntry(storeAt, rapid.Bool().Draw(t, "resume"))
	case 5:
		return domain.NewEscalatedEntry(domain.NewStamp(storeAt, 0, "", 0), domain.RestartBurst, "", 0)
	}
	return domain.NewWokeEntry(stamp)
}

func TestRecordFileSetsAsideUnreadableLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "record.jsonl")
	store := recordfile.NewRecordFile(path, storeNow, nil)
	run := domain.NewRun(domain.StepDesign, domain.NewTarget("a", ""), 1)
	if _, err := store.Append(domain.NewIssuedEntry(domain.NewStamp(storeAt, 1, "r1/a", 1), run, storeAt.Add(domain.Hour))); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteString("{壊れた行\n" +
		`{"format":1,"kind":"closed","lane":"r1/a","at":"2026-12-19T00:00:00Z"}` + "\n" +
		`{"format":2,"kind":"spawned","lane":"r1/a","round":1,"at":"2026-12-19T00:00:00Z","token":5,"pgid":3,"started_at":"x"}` + "\n")
	if cerr := f.Close(); err != nil || cerr != nil {
		t.Fatal(err, cerr)
	}
	read, err := recordfile.NewRecordReader(path).Entries()
	if err != nil || len(read) != 1 {
		t.Fatalf("読みだけの口は読める・畳める行だけを返すはず: %v %d", err, len(read))
	}
	if _, err := os.Stat(path + ".unreadable"); !os.IsNotExist(err) {
		t.Fatalf("読みだけの口が寄せた: %v", err)
	}
	rec, err := store.Load()
	if err != nil || rec.UnreadableLines() != 3 || rec.Lane("r1/a").State() != domain.Running {
		t.Fatalf("読めない行を寄せて進むはず: %v %d %s", err, rec.UnreadableLines(), rec.Lane("r1/a").State())
	}
	aside, err := os.ReadFile(path + ".unreadable")
	if err != nil || strings.Count(string(aside), "\n") != 3 {
		t.Fatalf("寄せた行が別のファイルに3行あるはず: %v %q", err, aside)
	}
	again, err := store.Entries()
	if err != nil || len(again) != 2 || again[1].Cause() != domain.UnreadableLines || again[1].Count() != 3 {
		t.Fatalf("2度目の読みで寄せ直した・寄せた1行が無い: %v %d", err, len(again))
	}
}

func TestReadFormatFromTheHeadLine(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "record.jsonl")
	if _, ok, err := recordfile.ReadRecordFormat(path); ok || err != nil {
		t.Fatalf("記録が無いのに版がある: %v %v", ok, err)
	}
	if _, err := recordfile.NewRecordFile(path, storeNow, nil).Append(domain.NewLoopStartedEntry(storeAt, "2.0.0", "d", 2)); err != nil {
		t.Fatal(err)
	}
	if got, ok, err := recordfile.ReadRecordFormat(path); !ok || err != nil || got != recordfile.LineFormat {
		t.Fatalf("頭の版が %d %v %v（期待 %d）", got, ok, err, recordfile.LineFormat)
	}
	other := filepath.Join(dir, "other.jsonl")
	for _, c := range []struct {
		text string
		ok   bool
	}{{"\n{\"format\":1,\"kind\":\"x\"}\n", true}, {"{壊れた\n{\"format\":0}\n{\"format\":1,\"kind\":\"x\"}\n", true}, {"{壊れた\n", false}} {
		if err := os.WriteFile(other, []byte(c.text), 0o600); err != nil {
			t.Fatal(err)
		}
		got, ok, err := recordfile.ReadRecordFormat(other)
		if ok != c.ok || err != nil || (ok && got != 1) {
			t.Fatalf("%q の頭の版: %d %v %v", c.text, got, ok, err)
		}
	}
}

func TestWatchedRecordFileSeesEveryAcceptedLine(t *testing.T) {
	dir, runs := t.TempDir(), 0
	rapid.Check(t, func(r *rapid.T) {
		runs++
		path := filepath.Join(dir, fmt.Sprintf("watched-%d.jsonl", runs))
		var seen []domain.Record
		store := recordfile.NewRecordFile(path, storeNow, func(rec domain.Record) { seen = append(seen, rec) })
		accepted := 0
		for i := rapid.IntRange(1, 30).Draw(r, "lines"); i > 0; i-- {
			rec, err := store.Load()
			if err != nil {
				r.Fatalf("記録を読めない: %v", err)
			}
			if _, err := store.Append(storeEntry(r, rec)); err == nil {
				accepted++
			}
		}
		reloaded, err := store.Load()
		if err != nil || len(seen) != accepted {
			r.Fatalf("受け付けた行 %d に対して写しの口を %d 回呼んだ: %v", accepted, len(seen), err)
		}
		if accepted > 0 && fmt.Sprint(seen[len(seen)-1]) != fmt.Sprint(reloaded) {
			r.Fatalf("最後に受けた記録が、読み直した記録と違う")
		}
	})
}
