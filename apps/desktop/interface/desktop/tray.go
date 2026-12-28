//declscope:core

package desktop

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/sogengineer/improvement-loop-skills/apps/desktop/application/menubar"
	"github.com/sogengineer/improvement-loop-skills/apps/desktop/application/wording"
)

func (s *shell) addTray() {
	s.tray = s.app.SystemTray.New()
	s.tray.SetTooltip(wording.AppName)
	s.tray.SetTemplateIcon(s.config.Icon)
	s.trayItems = s.trayMenu()
	s.tray.SetMenu(s.trayItems)
	// WHY: Mac にはメニューを開く直前の口が無く、押されたときに作り直さないと一覧が古いまま出る
	openFresh := func() {
		old := s.trayItems
		s.trayItems = s.trayMenu()
		s.tray.SetMenu(s.trayItems)
		old.Destroy()
		s.tray.OpenMenu()
	}
	s.tray.OnClick(openFresh)
	s.tray.OnRightClick(openFresh)
}

func (s *shell) trayMenu() *application.Menu {
	s.mu.Lock()
	entries := s.state.Entries
	s.mu.Unlock()
	menu := s.app.NewMenu()
	for _, e := range entries {
		switch e.Action {
		case menubar.ActionSeparator:
			menu.AddSeparator()
		case menubar.ActionNone:
			menu.Add(e.Label).SetEnabled(false)
		case menubar.ActionOpen, menubar.ActionShow:
			menu.Add(e.Label).OnClick(func(*application.Context) { s.open(e.Hash) })
		case menubar.ActionQuit:
			menu.Add(e.Label).OnClick(func(*application.Context) { s.app.Quit() })
		}
	}
	return menu
}
