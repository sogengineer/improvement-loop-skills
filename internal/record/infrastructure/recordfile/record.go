package recordfile

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/application/record"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
)

const (
	recordLineStart = 64 * 1024
	recordLineMax   = 16 * 1024 * 1024
)

// WHY: 別の版の記録を読めない行として寄せると前のループが消えるので、1字も書かずに断る
var ErrRecordOtherFormat = message.Errorf("古い形のループで、この版では進めない（記録には何も書かない）",
	"this loop uses an old format that this version cannot run (nothing is written to the record)")

type recordStore struct {
	path  string
	now   func() domain.Instant
	watch RecordWatch
}

// WHY: 1行を書いた直後に、同じロックの中で畳んだ記録を受ける口。Board の配信（別のプロセス）が読む写しを、書き手が2つ（ランナーと人の指示）あっても古い記録で上書きしないため
type RecordWatch func(domain.Record)

func NewRecordFile(path string, now func() domain.Instant, watch RecordWatch) record.RecordPort {
	return &recordStore{path: path, now: now, watch: watch}
}

func NewRecordReader(path string) record.RecordReader {
	return &recordReader{path: path}
}

func (s *recordStore) Load() (domain.Record, error) {
	rec, _, err := s.locked()
	return rec, err
}

func (s *recordStore) Entries() ([]domain.Entry, error) {
	_, entries, err := s.locked()
	return entries, err
}

func (s *recordStore) locked() (domain.Record, []domain.Entry, error) {
	unlock, err := recordLock(s.path)
	if err != nil {
		return domain.NewRecord(), nil, err
	}
	defer unlock()
	return s.read()
}

// WHY: 読み直した記録に当ててから1行を書く。ランナーと人の指示の2つの書き手を、ロックで1つずつ通す
func (s *recordStore) Append(e domain.Entry) (domain.Record, error) {
	unlock, err := recordLock(s.path)
	if err != nil {
		return domain.NewRecord(), err
	}
	defer unlock()
	rec, _, err := s.read()
	if err != nil {
		return rec, err
	}
	next, err := rec.Apply(e)
	if err != nil {
		return rec, err
	}
	line, err := EncodeLine(e)
	if err != nil {
		return rec, err
	}
	if err := recordAppendLines(s.path, [][]byte{line}); err != nil {
		return rec, err
	}
	if s.watch != nil {
		s.watch(next)
	}
	return next, nil
}

func (s *recordStore) read() (domain.Record, []domain.Entry, error) {
	scan, err := recordScan(s.path)
	if err != nil {
		return domain.NewRecord(), nil, err
	}
	rec, refused := domain.FoldRecord(scan.entries)
	if len(scan.bad) == 0 && len(refused) == 0 {
		return rec, scan.entries, nil
	}
	return s.setAside(scan, refused)
}

// WHY: 起きるたびに同じ行で落ちないよう、読めない行は別のファイルへ寄せて残りで進む
func (s *recordStore) setAside(scan recordLines, refused []int) (domain.Record, []domain.Entry, error) {
	skip := map[int]bool{}
	bad := scan.bad
	for _, i := range refused {
		skip[i] = true
		bad = append(bad, scan.good[i])
	}
	var kept [][]byte
	var keptEntries []domain.Entry
	for i, line := range scan.good {
		if !skip[i] {
			kept = append(kept, line)
			keptEntries = append(keptEntries, scan.entries[i])
		}
	}
	notice := domain.NewEscalatedEntry(domain.NewStamp(s.now(), 0, "", 0), domain.UnreadableLines, "", len(bad))
	line, err := EncodeLine(notice)
	if err != nil {
		return domain.NewRecord(), nil, err
	}
	if err := recordAppendLines(s.path+".unreadable", bad); err != nil {
		return domain.NewRecord(), nil, err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, recordJoin(append(kept, line)), 0o600); err != nil {
		return domain.NewRecord(), nil, message.Errorf("寄せた後の記録を書けない: %w", "cannot write the record after setting lines aside: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return domain.NewRecord(), nil, message.Errorf("寄せた後の記録に入れ替えられない: %w", "cannot swap in the record after setting lines aside: %w", err)
	}
	keptEntries = append(keptEntries, notice)
	rec, _ := domain.FoldRecord(keptEntries)
	return rec, keptEntries, nil
}

type recordReader struct {
	path string
}

// WHY: 読めない行と、畳むと受け付けない行を飛ばす。書き手が次に読み直すときに寄せるので、ここでは書かない
func (r *recordReader) Entries() ([]domain.Entry, error) {
	unlock, err := recordLock(r.path)
	if err != nil {
		return nil, err
	}
	defer unlock()
	scan, err := recordScan(r.path)
	if err != nil {
		return nil, err
	}
	_, refused := domain.FoldRecord(scan.entries)
	skip := map[int]bool{}
	for _, i := range refused {
		skip[i] = true
	}
	var kept []domain.Entry
	for i, e := range scan.entries {
		if !skip[i] {
			kept = append(kept, e)
		}
	}
	return kept, nil
}

// WHY: 壊れた頭の行で起きる手前に落ち続けないよう、読めない行は飛ばす
func ReadRecordFormat(path string) (format int, ok bool, err error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, message.Errorf("記録を開けない: %w", "cannot open the record: %w", err)
	}
	defer func() {
		_ = f.Close() // WHY: 読むだけのファイル。閉じる誤りで失う物は無い
	}()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, recordLineStart), recordLineMax)
	for scanner.Scan() {
		var head struct {
			Format int `json:"format"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &head); err != nil || head.Format <= 0 {
			continue
		}
		return head.Format, true, nil
	}
	return 0, false, scanner.Err()
}

// WHY: good と entries の順と数がずれると、寄せる行を取り違える
type recordLines struct {
	good    [][]byte
	entries []domain.Entry
	bad     [][]byte
}

func recordScan(path string) (recordLines, error) {
	var out recordLines
	if format, ok, err := ReadRecordFormat(path); err == nil && ok && format != LineFormat {
		return out, message.Errorf("%w: 記録の形の版 %d（この版は %d）", "%w: record format version %d (this version uses %d)", ErrRecordOtherFormat, format, LineFormat)
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, message.Errorf("記録を読めない: %w", "cannot read the record: %w", err)
	}
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 0, recordLineStart), recordLineMax)
	for scanner.Scan() {
		line := append([]byte(nil), scanner.Bytes()...)
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		e, err := DecodeLine(line)
		if err != nil {
			out.bad = append(out.bad, line)
			continue
		}
		out.entries, out.good = append(out.entries, *e), append(out.good, line)
	}
	if err := scanner.Err(); err != nil {
		return recordLines{}, message.Errorf("記録を行に分けられない: %w", "cannot split the record into lines: %w", err)
	}
	return out, nil
}

func recordLock(path string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, message.Errorf("記録のフォルダを作れない: %w", "cannot create the record folder: %w", err)
	}
	f, err := oslock.Hold(path + ".lock")
	if err != nil {
		return nil, message.Errorf("記録のロックを取れない: %w", "cannot take the record lock: %w", err)
	}
	return func() {
		_ = f.Close() // WHY: 閉じればロックが外れる。閉じる誤りは、プロセスが終われば OS が外すので返さない
	}, nil
}

func recordJoin(lines [][]byte) []byte {
	var buf []byte
	for _, line := range lines {
		buf = append(append(buf, line...), '\n')
	}
	return buf
}

// WHY: 1行は1回の write で書き、同期してから返す（仕様の外の仮定: 1行は丸ごと入るか入らないか）
func recordAppendLines(path string, lines [][]byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return message.Errorf("記録を開けない: %w", "cannot open the record: %w", err)
	}
	defer func() {
		_ = f.Close() // WHY: 書いた行は Sync で確かめる。その後に閉じる誤りで失う物は無い
	}()
	if _, err := f.Write(recordJoin(lines)); err != nil {
		return message.Errorf("記録に書けない: %w", "cannot write to the record: %w", err)
	}
	if err := f.Sync(); err != nil {
		return message.Errorf("記録を同期できない: %w", "cannot sync the record: %w", err)
	}
	return nil
}
