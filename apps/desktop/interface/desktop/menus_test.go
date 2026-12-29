//declscope:core

package desktop

import (
	"slices"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/sogengineer/improvement-loop-skills/apps/desktop/application/wording"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

func labelsOf(menu *application.Menu) []string {
	var out []string
	for i := 0; menu.ItemAt(i) != nil; i++ {
		item := menu.ItemAt(i)
		if item.IsSeparator() {
			continue
		}
		out = append(out, item.Label())
		if sub := item.GetSubmenu(); sub != nil {
			out = append(out, labelsOf(sub)...)
		}
	}
	return out
}

func TestTheMenusAreWrittenInTheGivenLanguage(t *testing.T) {
	app := application.New(application.Options{Name: wording.AppName})
	for language, want := range map[message.Language][]string{
		message.Japanese: {
			"Loop Board", "Loop Board について", "ログイン時に開く", "Loop Board を隠す", "ほかを隠す", "すべてを表示", "Loop Board を終了",
			"ファイル", "ループのフォルダを足す…", "閉じる",
			"編集", "取り消す", "やり直す", "カット", "コピー", "ペースト", "すべてを選択",
			"表示", "読み込み直す", "実際のサイズ", "拡大", "縮小", "フルスクリーンにする",
			"ウインドウ", "しまう", "拡大／縮小",
		},
		message.English: {
			"Loop Board", "About Loop Board", "Open at Login", "Hide Loop Board", "Hide Others", "Show All", "Quit Loop Board",
			"File", "Add Loop Folder…", "Close",
			"Edit", "Undo", "Redo", "Cut", "Copy", "Paste", "Select All",
			"View", "Reload", "Actual Size", "Zoom In", "Zoom Out", "Enter Full Screen",
			"Window", "Minimize", "Zoom",
		},
	} {
		s := &shell{app: app, config: Config{Language: language}}
		s.setMenus()
		if got := labelsOf(app.Menu.GetApplicationMenu()); !slices.Equal(got, want) {
			t.Errorf("%s: %q（%q のはず）", language, got, want)
		}
	}
}
