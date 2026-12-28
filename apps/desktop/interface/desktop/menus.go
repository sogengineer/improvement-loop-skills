//declscope:core

package desktop

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/sogengineer/improvement-loop-skills/apps/desktop/application/wording"
)

type roleItem struct {
	role  application.Role
	label string
}

func (s *shell) setMenus() *application.MenuItem {
	bar := s.app.NewMenu()
	own := bar.AddSubmenu(wording.AppName)
	addRoles(own, roleItem{application.About, wording.About})
	own.AddSeparator()
	login := own.AddCheckbox(wording.OpenAtLogin, false)
	login.OnClick(func(*application.Context) { s.toggleLogin(login) })
	own.AddSeparator()
	addRoles(own, roleItem{application.Hide, wording.Hide}, roleItem{application.HideOthers, wording.HideOthers},
		roleItem{application.ShowAll, wording.ShowAll})
	own.AddSeparator()
	addRoles(own, roleItem{application.Quit, wording.Quit})

	file := bar.AddSubmenu(wording.MenuFile)
	file.Add(wording.AddLoops).OnClick(func(*application.Context) {
		s.open("")
		s.chooseLoops()
	})
	addRoles(file, roleItem{application.CloseWindow, wording.CloseWindow})

	edit := bar.AddSubmenu(wording.MenuEdit)
	addRoles(edit, roleItem{application.Undo, wording.Undo}, roleItem{application.Redo, wording.Redo})
	edit.AddSeparator()
	addRoles(edit, roleItem{application.Cut, wording.Cut}, roleItem{application.Copy, wording.Copy},
		roleItem{application.Paste, wording.Paste}, roleItem{application.SelectAll, wording.SelectAll})

	view := bar.AddSubmenu(wording.MenuView)
	addRoles(view, roleItem{application.Reload, wording.Reload})
	view.AddSeparator()
	addRoles(view, roleItem{application.ResetZoom, wording.ResetZoom}, roleItem{application.ZoomIn, wording.ZoomIn},
		roleItem{application.ZoomOut, wording.ZoomOut})
	view.AddSeparator()
	addRoles(view, roleItem{application.ToggleFullscreen, wording.Fullscreen})

	addRoles(bar.AddSubmenu(wording.MenuWindow), roleItem{application.Minimise, wording.Minimise}, roleItem{application.Zoom, wording.Zoom})
	s.app.Menu.Set(bar)
	return login
}

// WHY: 標準の動きは役で足さないと効かない。役の名前は英語なので、足した後に替える
func addRoles(menu *application.Menu, items ...roleItem) {
	for _, item := range items {
		menu.AddRole(item.role)
		if added := menu.FindByRole(item.role); added != nil {
			added.SetLabel(item.label)
		}
	}
}

func (s *shell) showLogin(item *application.MenuItem) {
	on, err := s.app.Autostart.IsEnabled()
	if err != nil {
		s.say(err)
	}
	item.SetChecked(on)
}

func (s *shell) toggleLogin(item *application.MenuItem) {
	wanted := item.Checked()
	var err error
	if wanted {
		err = s.app.Autostart.Enable()
	} else {
		err = s.app.Autostart.Disable()
	}
	s.showLogin(item)
	switch {
	case err != nil:
		s.say(err)
		s.tell(wording.LoginFailed + "\n" + err.Error())
	case wanted && !item.Checked():
		s.tell(wording.NeedsApproval)
	}
}
