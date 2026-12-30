//declscope:core

package desktop

import (
	"encoding/json"
	"errors"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/sogengineer/improvement-loop-skills/apps/desktop/application/wording"
	"github.com/sogengineer/improvement-loop-skills/apps/desktop/infrastructure/windowframe"
	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/source"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

const (
	width     = 1440
	height    = 900
	minWidth  = 390
	minHeight = 600
	frameName = "board"

	// WHY: 画面は Wails の runtime を読まないので、これを送らないと ExecJS がたまったまま実行されない
	readySignal = `window._wails&&window._wails.invoke&&window._wails.invoke("wails:runtime:ready")`
)

func (s *shell) openWindow() {
	s.window = s.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: wording.AppName, Width: width, Height: height, MinWidth: minWidth, MinHeight: minHeight,
		// WHY: 出す窓として作ると、Wails は画面を読み直すたびに、隠した窓も出す
		URL: "/", Hidden: true, JS: readySignal,
	})
	s.window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		s.window.Hide()
		e.Cancel()
	})
	if s.config.Hidden {
		return
	}
	s.window.OnWindowEvent(events.Mac.WebViewDidFinishNavigation, func(*application.WindowEvent) {
		if s.opened.CompareAndSwap(false, true) {
			s.show()
			s.firstShow()
		}
	})
}

func jump(hash string) (string, error) {
	value, err := json.Marshal(hash)
	return "location.hash=" + string(value), err
}

// WHY: sync.Once で1回にすると、主のスレッドからも呼ばれたとき、互いに待ち続けて固まる
func (s *shell) show() {
	application.InvokeSync(func() {
		if at := s.window.NativeWindow(); at != nil && !s.placed {
			windowframe.Restore(at, frameName)
			s.placed = true
		}
	})
	s.window.Show()
}

// WHY: 初めの知らせは閉じるまで戻らないので、行き先を先に渡す
func (s *shell) open(hash string) {
	s.show()
	s.window.Focus()
	if hash != "" {
		script, err := jump(hash)
		if err != nil {
			s.say(err)
		} else {
			s.window.ExecJS(script)
		}
	}
	s.firstShow()
}

// WHY: 窓を出さずに始めたときに知らせを出すと、手元の作業へ割り込む
func (s *shell) firstShow() {
	if !s.shown.CompareAndSwap(false, true) || !s.settled() {
		return
	}
	if err := s.config.Loopctl(); err != nil {
		s.say(err)
		s.tell(wording.NoLoopctl.In(s.config.Language))
	}
	if errors.Is(s.config.Finder.Check(), source.ErrNoLoops) {
		s.chooseLoops()
	}
	s.askNotifications()
}

// WHY: 終える途中で先へ進むと、知らせの窓や通知の許可の問いが、消えるアプリから出る
func (s *shell) settled() bool {
	<-s.ready.Done()
	return s.running.Err() == nil
}

func (s *shell) chooseLoops() {
	if !s.settled() {
		return
	}
	title := wording.ChooseLoops.In(s.config.Language)
	dir, err := s.app.Dialog.OpenFile().CanChooseDirectories(true).CanChooseFiles(false).
		SetTitle(title).SetMessage(title).AttachToWindow(s.window).PromptForSingleSelection()
	if err != nil {
		s.say(err)
		return
	}
	if dir == "" {
		return
	}
	if err := source.AddLoops(dir); err != nil {
		s.say(err)
		s.tell(wording.AddFailed.In(s.config.Language) + "\n" + message.FromError(err).In(s.config.Language))
	}
}

// WHY: 返す場所は Go の中だけで使う。画面へ渡すと、手元のどのファイルも上げる口になる
func (s *shell) chooseVideo() (string, error) {
	if !s.settled() {
		return "", nil
	}
	title := wording.ChooseVideo.In(s.config.Language)
	return s.app.Dialog.OpenFile().CanChooseFiles(true).AddFilter("MP4", "*.mp4").
		SetTitle(title).SetMessage(title).AttachToWindow(s.window).PromptForSingleSelection()
}

func (s *shell) tell(text string) {
	s.app.Dialog.Info().SetTitle(wording.AppName).SetMessage(text).AttachToWindow(s.window).Show()
}
