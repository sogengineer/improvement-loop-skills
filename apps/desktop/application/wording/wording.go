//declscope:core

package wording

import (
	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardalert"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

const AppName = "Loop Board"

var (
	MenuFile   = message.New("ファイル", "File")
	MenuEdit   = message.New("編集", "Edit")
	MenuView   = message.New("表示", "View")
	MenuWindow = message.New("ウインドウ", "Window")

	About       = message.New("Loop Board について", "About Loop Board")
	OpenAtLogin = message.New("ログイン時に開く", "Open at Login")
	Hide        = message.New("Loop Board を隠す", "Hide Loop Board")
	HideOthers  = message.New("ほかを隠す", "Hide Others")
	ShowAll     = message.New("すべてを表示", "Show All")
	Quit        = message.New("Loop Board を終了", "Quit Loop Board")
	AddLoops    = message.New("ループのフォルダを足す…", "Add Loop Folder…")
	CloseWindow = message.New("閉じる", "Close")
	Undo        = message.New("取り消す", "Undo")
	Redo        = message.New("やり直す", "Redo")
	Cut         = message.New("カット", "Cut")
	Copy        = message.New("コピー", "Copy")
	Paste       = message.New("ペースト", "Paste")
	SelectAll   = message.New("すべてを選択", "Select All")
	Reload      = message.New("読み込み直す", "Reload")
	ResetZoom   = message.New("実際のサイズ", "Actual Size")
	ZoomIn      = message.New("拡大", "Zoom In")
	ZoomOut     = message.New("縮小", "Zoom Out")
	Fullscreen  = message.New("フルスクリーンにする", "Enter Full Screen")
	Minimise    = message.New("しまう", "Minimize")
	Zoom        = message.New("拡大／縮小", "Zoom")

	NoTurns   = message.New("対応待ちはありません", "Nothing is waiting for you")
	OpenBoard = message.New("Loop Board を開く", "Open Loop Board")
	QuitShort = message.New("終了", "Quit")

	ChooseLoops = message.New("ループのフォルダが入っているフォルダを選んでください", "Choose the folder that contains your loop folders")
	ChooseVideo = message.New("PR に付ける解説動画（MP4）を選んでください", "Choose the explainer video (MP4) to attach to the PR")
	NoLoopctl   = message.New("loopctl が見つからないので、答えや指示を送れません。見ることはできます。アプリを入れ直してください。",
		"loopctl wasn't found, so you can't send answers or instructions. You can still view the board. Reinstall the app.")
	NeedsApproval = message.New("ログイン時に開くには許可が要ります。システム設定の「一般」の「ログイン項目」で Loop Board を許可してください。",
		"Opening at login needs permission. Allow Loop Board in System Settings, under General, Login Items.")
	LoginFailed = message.New("ログイン時に開く設定を変えられませんでした", "Couldn't change the Open at Login setting")
	AddFailed   = message.New("ループのフォルダを足せませんでした", "Couldn't add the loop folder")

	untitled = message.New("題の無い対応待ち", "Untitled item waiting for you")
	noReason = message.New("ランナーが停止しています", "The runner is stopped")
)

func Version(version string) message.Text { return message.New("版 %s", "Version %s", version) }

func Turns(n int) message.Text {
	return message.New("あなたの対応待ち %d件", "Your turn: %d", n)
}

// WHY: 英語の OS は「“Loop Board” is trying to」を前に付けるので、動詞から始める
func ConfirmMerge(n int) message.Text {
	if n == 1 {
		return message.New("PR %d本をマージします", "merge %d PR", n)
	}
	return message.New("PR %d本をマージします", "merge %d PRs", n)
}

func More(n int) message.Text { return message.New("ほか %d件", "%d more", n) }

func Ready(n int) message.Text { return message.New("マージ待ち %d件", "Awaiting merge: %d", n) }

func NoticeTitle(kind boardalert.Kind) message.Text {
	switch kind {
	case boardalert.KindStopped:
		return message.New("ループが止まりました", "A loop has stopped")
	case boardalert.KindReady:
		return message.New("PR ができました", "PR is ready")
	case boardalert.KindTurn:
	}
	return message.New("あなたの対応待ち", "Your turn")
}

func Counted(kind boardalert.Kind, n int) message.Text {
	return message.New("%s %d件", "%s: %d", NoticeTitle(kind), n)
}

// WHY: 停止の理由や周の問いの題は空のことがあり、そのままでは字の無い行と通知になる
func Subject(n boardalert.Notice, language message.Language) string {
	switch {
	case n.Title != "":
		return n.Title
	case n.Kind == boardalert.KindStopped:
		return noReason.In(language)
	}
	return untitled.In(language)
}
