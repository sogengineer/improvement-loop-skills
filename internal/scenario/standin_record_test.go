//go:build unix

//declscope:namespace standin

package scenario

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/infrastructure/clock"
)

//declscope:shared
const (
	standinRecordName = "record.jsonl"
	standinRootEnv    = "LOOP_SCENARIO_ROOT"
	standinResumeEnv  = "LOOP_SCENARIO_RESUME"
	standinLeaseEnv   = "LOOP_SCENARIO_LEASE_MS"
)

const (
	standinAsideName = standinRecordName + ".unreadable"
	standinRound     = 1
)

func standinNow() domain.Instant {
	return domain.Instant(clock.NewClock().Now())
}

// WHY: ランナーのロックを使い回すと、ランナーが動く間は人の答えと指示を記録に書けない
func standinLocked(loop string, fn func(path string) error) error {
	lock, err := os.OpenFile(filepath.Join(loop, standinRecordName+".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("記録のロックを開けない: %w", err)
	}
	defer func() {
		_ = lock.Close() // WHY: 閉じればロックも外れる
	}()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return fmt.Errorf("記録のロックを取れない: %w", err)
	}
	return fn(filepath.Join(loop, standinRecordName))
}

func standinAppend(loop string, entries ...domain.Entry) error {
	return standinLocked(loop, func(path string) error {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return fmt.Errorf("記録を開けない: %w", err)
		}
		defer func() {
			_ = f.Close() // WHY: 追記は Write の誤りで分かる
		}()
		for _, e := range entries {
			raw, err := recordfile.EncodeLine(e)
			if err != nil {
				return fmt.Errorf("記録の行を作れない: %w", err)
			}
			if _, err := f.Write(append(raw, '\n')); err != nil {
				return fmt.Errorf("記録を書けない: %w", err)
			}
		}
		return nil
	})
}

func standinSetAside(loop string) (int, error) {
	moved := 0
	err := standinLocked(loop, func(path string) error {
		raw, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("記録を読めない: %w", err)
		}
		var keep, aside []string
		for _, line := range strings.Split(strings.TrimRight(string(raw), "\n"), "\n") {
			if line == "" {
				continue
			}
			if _, err := recordfile.DecodeLine([]byte(line)); err != nil {
				aside = append(aside, line)
				continue
			}
			keep = append(keep, line)
		}
		if len(aside) == 0 {
			return nil
		}
		moved = len(aside)
		f, err := os.OpenFile(filepath.Join(loop, standinAsideName), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return fmt.Errorf("寄せ先を開けない: %w", err)
		}
		defer func() {
			_ = f.Close() // WHY: 追記は Write の誤りで分かる
		}()
		if _, err := f.WriteString(strings.Join(aside, "\n") + "\n"); err != nil {
			return fmt.Errorf("寄せ先に書けない: %w", err)
		}
		body := strings.Join(keep, "\n")
		if body != "" {
			body += "\n"
		}
		if err := os.WriteFile(path+".tmp", []byte(body), 0o600); err != nil {
			return fmt.Errorf("記録を書き直せない: %w", err)
		}
		return os.Rename(path+".tmp", path)
	})
	return moved, err
}

func standinEntries(loop string) ([]domain.Entry, error) {
	raw, err := os.ReadFile(filepath.Join(loop, standinRecordName))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("記録を読めない: %w", err)
	}
	var out []domain.Entry
	for _, line := range strings.Split(string(raw), "\n") {
		if e, err := recordfile.DecodeLine([]byte(line)); err == nil && e != nil {
			out = append(out, *e)
		}
	}
	return out, nil
}

//declscope:shared
func standinInstruct(loop, lane, instruction string) error {
	round := standinRound
	if lane == "" {
		round = 0
	}
	return standinAppend(loop, domain.NewInstructionEntry(domain.NewStamp(standinNow(), round, lane, 0), domain.Instruction(instruction)))
}

//declscope:shared
func standinAnswer(loop, lane string, a result.Answer) error {
	raw, err := json.Marshal(a)
	if err != nil {
		return fmt.Errorf("答えを作れない: %w", err)
	}
	return standinAppend(loop, domain.NewAnsweredEntry(domain.NewStamp(standinNow(), standinRound, lane, 0), string(raw)))
}
