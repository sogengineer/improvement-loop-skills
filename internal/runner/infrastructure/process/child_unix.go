//go:build unix

//declscope:namespace child

package process

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"syscall"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
)

const (
	childLineBytes = 16 * 1024 * 1024
	childTailRunes = 400
)

//declscope:shared
type child struct {
	pid      int
	started  string
	token    int64
	signal   *os.File
	output   string
	report   string
	end      *application.ChildEnd
	reaped   bool
	language message.Language
}

func (c *child) Token() int64 {
	return c.token
}

func (c *child) Group() domain.Group {
	return domain.NewGroup(c.pid, c.started)
}

func (c *child) Release() error {
	_, err := c.signal.Write([]byte{processGoSignal})
	if cerr := c.signal.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return message.Errorf("子に合図を送れない: %w", "Cannot signal the child process: %w", err)
	}
	return nil
}

func (c *child) Ended() (application.ChildEnd, bool) {
	if c.end != nil {
		return *c.end, true
	}
	if !c.reap() {
		return application.ChildEnd{}, false
	}
	end := application.ChildEnd{ReplyWritten: childWritten(c.report), Usage: childUsage(c.output, c.language), Tail: childTail(c.output)}
	c.end = &end
	return end, true
}

// WHY: 回収すると組の番号が使い回されうるので、残った孫は回収の前（ゾンビの間）に止める
//
//declscope:shared
func (c *child) reap() bool {
	// WHY: 回収待ちと見えないまま回収すると、見た後に終わった子の組が止まらずに残る
	if c.reaped || !processZombie(c.pid) {
		return c.reaped
	}
	_ = syscall.Kill(-c.pid, syscall.SIGKILL) // WHY: 孫が居なければ ESRCH。回収の成否で終わりを決める
	var ws syscall.WaitStatus
	got, err := syscall.Wait4(c.pid, &ws, syscall.WNOHANG, nil)
	c.reaped = got == c.pid || errors.Is(err, syscall.ECHILD)
	return c.reaped
}

func childTail(path string) string {
	raw, _ := os.ReadFile(path) // WHY: 読めなければ添える字が無いだけで、終わりの扱いは変わらない
	text := []rune(strings.TrimSpace(string(raw)))
	return string(text[max(0, len(text)-childTailRunes):])
}

func childWritten(path string) bool {
	info, err := os.Stat(path)
	return path != "" && err == nil && !info.IsDir() && info.Size() > 0
}

// WHY: assistant の行は同じ message.id が重なるので、行ごとに足すとトークンを多く数える
func childUsage(path string, l message.Language) domain.Usage {
	f, err := os.Open(path)
	if err != nil {
		return domain.NewMissingUsage(message.New("子の出力を読めない", "Cannot read the child process output").In(l))
	}
	defer func() {
		_ = f.Close() // WHY: 読むだけのファイル。閉じる誤りで失う物は無い
	}()
	seen := map[string]bool{}
	var input, output, cache int64
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), childLineBytes)
	for scanner.Scan() {
		var event struct {
			Type    string `json:"type"`
			Message struct {
				ID    string           `json:"id"`
				Usage map[string]int64 `json:"usage"`
			} `json:"message"`
		}
		if json.Unmarshal(scanner.Bytes(), &event) != nil || event.Type != "assistant" || seen[event.Message.ID] {
			continue
		}
		seen[event.Message.ID] = true
		input += event.Message.Usage["input_tokens"]
		output += event.Message.Usage["output_tokens"]
		cache += event.Message.Usage["cache_creation_input_tokens"] + event.Message.Usage["cache_read_input_tokens"]
	}
	return domain.NewUsage(input, output, cache)
}
