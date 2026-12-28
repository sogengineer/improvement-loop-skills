//declscope:core

package boardhttp

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sync/errgroup"
)

const (
	ledgerStart = iota
	ledgerLeave
	ledgerReply
	ledgerMoves
)

// WHY: 壊れた作りでも、固まらずに落ちるようにする。正しい作りでは、この長さを待つことはない
const ledgerPatience = 5 * time.Second

type ledgerTalk struct {
	key            string
	begun, replied chan struct{}
	ended          chan int
	leave          context.CancelFunc
}

func (l *ledgerTalk) claude(ctx context.Context, _ []byte) ([]byte, error) {
	select {
	case l.begun <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case <-l.replied:
		return []byte(talkReply), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (l *ledgerTalk) post(ctx context.Context, s *site) int {
	return s.post(talkPath+"?loop="+l.key, talkBody, func(r *http.Request) { *r = *r.WithContext(ctx) }).Code
}

func (l *ledgerTalk) refuses(s *site) string {
	patient, stop := context.WithTimeout(context.Background(), ledgerPatience)
	defer stop()
	if code := l.post(patient, s); code != http.StatusConflict {
		return "進んでいる間の2つ目が " + strconv.Itoa(code)
	}
	return ""
}

func (l *ledgerTalk) open(s *site) func() error {
	ctx, leave := context.WithCancel(context.Background())
	l.leave = leave
	return func() error {
		l.ended <- l.post(ctx, s)
		return nil
	}
}

func (l *ledgerTalk) begins() string {
	patient, stop := context.WithTimeout(context.Background(), ledgerPatience)
	defer stop()
	select {
	case <-l.begun:
		return ""
	case code := <-l.ended:
		return "空いているのに始まらず " + strconv.Itoa(code)
	case <-patient.Done():
		return "空いているのに始まらない"
	}
}

func (l *ledgerTalk) end(move int) string {
	if l.leave == nil {
		return ""
	}
	want := http.StatusBadGateway
	if move == ledgerReply {
		want = http.StatusOK
		l.replied <- struct{}{}
	} else {
		l.leave()
	}
	patient, stop := context.WithTimeout(context.Background(), ledgerPatience)
	defer stop()
	select {
	case code := <-l.ended:
		if code != want {
			return "終わりが " + strconv.Itoa(code)
		}
	case <-patient.Done():
		return "終わらない"
	}
	l.leave()
	l.leave = nil
	return ""
}

func TestLedgerPTalk02(t *testing.T) {
	t.Log("P-TALK-02")
	s := talkSite(t, nil)
	loops := []*ledgerTalk{{key: firstKey}, {key: secondKey}}
	for i, l := range loops {
		l.begun, l.replied, l.ended = make(chan struct{}), make(chan struct{}), make(chan int, 1)
		s.loops[i].Talk = l.claude
	}
	var all errgroup.Group
	all.SetLimit(2)
	step := func(l *ledgerTalk, move int) string {
		switch {
		case move != ledgerStart:
			return l.end(move)
		case l.leave != nil:
			return l.refuses(s)
		}
		all.Go(l.open(s))
		return l.begins()
	}
	const kinds = ledgerMoves * 2
	for code := 0; code < kinds*kinds*kinds*kinds; code++ {
		var done []int
		for rest := code; len(done) < 4; rest /= kinds {
			done = append(done, rest%kinds)
			if why := step(loops[rest%kinds/ledgerMoves], rest%ledgerMoves); why != "" {
				t.Fatalf("%v: %s", done, why)
			}
		}
		for _, l := range loops {
			if why := l.end(ledgerLeave); why != "" {
				t.Fatalf("%v の後: %s", done, why)
			}
		}
	}
	if err := all.Wait(); err != nil {
		t.Fatal(err)
	}
}

func ledgerProcess(file string) (*os.Process, bool) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		return nil, false
	}
	process, err := os.FindProcess(pid)
	return process, err == nil
}

// WHY: 合否は孫の生き死にで決める。孫の眠りの長さは、ハングを止める安全網にだけ使う
func TestLedgerPTalk03(t *testing.T) {
	t.Log("P-TALK-03")
	s, _, bin := talkLoop(t, "sleep 20 & echo $! > \"$d/pid\"\nwait\n")
	query := "?loop=" + s.server.Loops()[0].Loop.Key
	ctx, leave := context.WithCancel(context.Background())
	defer leave()
	var all errgroup.Group
	all.Go(func() error {
		s.post(talkPath+query, talkBody, func(r *http.Request) { *r = *r.WithContext(ctx) })
		return nil
	})
	grandchild, started := ledgerProcess(filepath.Join(bin, "pid"))
	for i := 0; i < 400 && !started; i++ {
		time.Sleep(25 * time.Millisecond)
		grandchild, started = ledgerProcess(filepath.Join(bin, "pid"))
	}
	if !started {
		t.Fatal("孫が起きない")
	}
	t.Cleanup(func() {
		_ = grandchild.Kill() // WHY: 試験の孫を残さない。もう居なければ誤りになるだけ
	})
	leave()
	for i := 0; grandchild.Signal(syscall.Signal(0)) == nil; i++ {
		if i == 200 {
			t.Fatal("通信をやめた後も孫が残っている")
		}
		time.Sleep(25 * time.Millisecond)
	}
	if err := all.Wait(); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(bin, "reply"), "exit 1\n")
	s.expect("鍵が外れる", s.post(talkPath+query, talkBody, nil), 502, failed)
}
