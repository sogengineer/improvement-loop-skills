//declscope:core

package makework

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/source"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
)

const (
	// WHY: wakarium の engine.ts の既定と同じにする
	defaultEngine = "http://127.0.0.1:10101"
	engineDir     = "engine"
	engineLock    = "engine.lock"
	askedName     = "engine.asked"

	probeLimit = 2 * time.Second
	startTries = 120
	startStep  = domain.Span(time.Second / time.Millisecond)
	guardStep  = domain.Span(10 * time.Second / time.Millisecond)
	sampleIdle = domain.Span(10 * time.Minute / time.Millisecond)
	// WHY: 頼む前の点検で起こしてから作業のロックを取るまでの間に止めない
	startGrace = domain.Span(2 * time.Minute / time.Millisecond)
)

var errNoEngine = message.Errorf("声のエンジンが動いていない。利用者の設定の voiceEngine に起こし方を書くか、エンジンを起こす",
	"the voice engine is not running: start it, or set voiceEngine in the user settings")

func engineAddress() string {
	if url := os.Getenv("TTS_URL"); url != "" {
		return url
	}
	return defaultEngine
}

func (s *Studio) engineUp(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, probeLimit)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, s.engineURL+"/version", nil)
	if err != nil {
		return false
	}
	reply, err := http.DefaultClient.Do(request)
	if err != nil {
		return false
	}
	_ = reply.Body.Close() // WHY: 状態の番号だけを読む
	return reply.StatusCode == http.StatusOK
}

// WHY: 止まっていれば番をするプロセスに起こさせて待つ。起こし方が無ければ起こさない
func (s *Studio) engine(ctx context.Context) error {
	// WHY: 応答だけを見て戻ると、番の落ちた声のエンジンが残り続ける
	if err := s.SweepEngine(); err != nil {
		return err
	}
	if s.engineUp(ctx) {
		return nil
	}
	words, err := source.VoiceEngine()
	if err != nil {
		return err
	}
	if len(words) == 0 {
		return errNoEngine
	}
	if !oslock.Held(filepath.Join(s.root, engineLock)) {
		if err := s.spawn([]string{"video", "engine"}, s.root, filepath.Join(s.root, "engine.log"), nil); err != nil {
			return err
		}
	}
	for range [startTries]struct{}{} {
		if s.engineUp(ctx) {
			return nil
		}
		if err := s.wait(ctx, startStep); err != nil {
			return err
		}
	}
	return errNoEngine
}

func (s *Studio) askedEngine() error {
	path := filepath.Join(s.root, askedName)
	at := time.UnixMilli(int64(s.now())).UTC()
	if err := errors.Join(os.WriteFile(path, nil, 0o600), os.Chtimes(path, at, at)); err != nil {
		return message.Errorf("声の頼みを控えられない: %w", "cannot note the voice request: %w", err)
	}
	return nil
}

func (s *Studio) lastAsked() domain.Instant {
	info, err := os.Stat(filepath.Join(s.root, askedName))
	if err != nil {
		return 0
	}
	return domain.Instant(info.ModTime().UnixMilli())
}

func (s *Studio) engineHeld(do func(dir string) error) error {
	lock, err := oslock.TryLock(filepath.Join(s.root, engineLock))
	if errors.Is(err, oslock.ErrLockHeld) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() {
		_ = lock.Close() // WHY: 閉じられなくても、プロセスが終われば OS がロックを外す
	}()
	dir := filepath.Join(s.root, engineDir)
	if err := os.MkdirAll(dir, ownerOnly); err != nil {
		return message.Errorf("声のエンジンの場所を作れない: %w", "cannot create the voice engine folder: %w", err)
	}
	// WHY: 番が落ちて残った物を止める。人が起こしたエンジンはこの場所で働かないので残る
	if err := halt(dir); err != nil {
		return err
	}
	return do(dir)
}

// WHY: 作っている間は、番が落ちて残った声のエンジンもエージェントが使っているので止めない
func (s *Studio) SweepEngine() error {
	if s.Flow.Store.Working() {
		return nil
	}
	return s.sweepOrphan()
}

func (s *Studio) sweepOrphan() error {
	return s.engineHeld(func(string) error { return nil })
}

// WHY: 声のエンジンの番をするプロセスの本体。自分で起こしたエンジンだけを止める
func (s *Studio) Guard(ctx context.Context) error {
	return s.engineHeld(func(dir string) error {
		words, err := source.VoiceEngine()
		if err != nil || len(words) == 0 || s.engineUp(ctx) {
			return err
		}
		cmd := exec.Command(words[0], words[1:]...)
		cmd.Dir = dir
		if err := cmd.Start(); err != nil {
			return message.Errorf("声のエンジンを起こせない: %w", "cannot start the voice engine: %w", err)
		}
		ended := make(chan struct{})
		var waiting errgroup.Group
		waiting.Go(func() error {
			defer close(ended)
			_ = cmd.Wait() // WHY: 止め方に依らず誤りで終わる
			return nil
		})
		s.watch(ctx, ended)
		_ = cmd.Process.Kill() // WHY: 場所を移るエンジンは下で引けないので、直に止める
		return errors.Join(waiting.Wait(), halt(dir))
	})
}

func (s *Studio) watch(ctx context.Context, ended <-chan struct{}) {
	started := s.now()
	for s.wait(ctx, guardStep) == nil {
		select {
		case <-ended:
			return
		default:
		}
		now := s.now()
		if !s.Flow.Store.Working() && now >= started.Add(startGrace) && now >= s.lastAsked().Add(sampleIdle) {
			return
		}
	}
}
