//declscope:core

package wording

import (
	"fmt"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardalert"
)

const (
	AppName = "Loop Board"

	MenuFile   = "ファイル"
	MenuEdit   = "編集"
	MenuView   = "表示"
	MenuWindow = "ウインドウ"

	About       = "Loop Board について"
	OpenAtLogin = "ログイン時に開く"
	Hide        = "Loop Board を隠す"
	HideOthers  = "ほかを隠す"
	ShowAll     = "すべてを表示"
	Quit        = "Loop Board を終了"
	AddLoops    = "ループのフォルダを足す…"
	CloseWindow = "閉じる"
	Undo        = "取り消す"
	Redo        = "やり直す"
	Cut         = "カット"
	Copy        = "コピー"
	Paste       = "ペースト"
	SelectAll   = "すべてを選択"
	Reload      = "読み込み直す"
	ResetZoom   = "実際のサイズ"
	ZoomIn      = "拡大"
	ZoomOut     = "縮小"
	Fullscreen  = "フルスクリーンにする"
	Minimise    = "しまう"
	Zoom        = "拡大／縮小"

	NoTurns   = "対応待ちはありません"
	OpenBoard = "Loop Board を開く"
	QuitShort = "終了"

	ChooseLoops   = "ループのフォルダが入っているフォルダを選んでください"
	NoLoopctl     = "loopctl が見つからないので、答えや指示を送れません。見ることはできます。アプリを入れ直してください。"
	NeedsApproval = "ログイン時に開くには許可が要ります。システム設定の「一般」の「ログイン項目」で Loop Board を許可してください。"
	LoginFailed   = "ログイン時に開く設定を変えられませんでした"
	AddFailed     = "ループのフォルダを足せませんでした"

	untitled = "題の無い対応待ち"
	noReason = "ランナーが停止しています"
)

func Version(version string) string { return "版 " + version }

func Turns(n int) string { return fmt.Sprintf("あなたの対応待ち %d件", n) }

func ConfirmMerge(n int) string { return fmt.Sprintf("PR %d本をマージします", n) }

func More(n int) string { return fmt.Sprintf("ほか %d件", n) }

func Ready(n int) string { return fmt.Sprintf("マージ待ち %d件", n) }

func NoticeTitle(kind boardalert.Kind) string {
	switch kind {
	case boardalert.KindStopped:
		return "ループが止まりました"
	case boardalert.KindReady:
		return "PR ができました"
	case boardalert.KindTurn:
	}
	return "あなたの対応待ち"
}

func Counted(kind boardalert.Kind, n int) string {
	return fmt.Sprintf("%s %d件", NoticeTitle(kind), n)
}

// WHY: 停止の理由や周の問いの題は空のことがあり、そのままでは字の無い行と通知になる
func Subject(n boardalert.Notice) string {
	switch {
	case n.Title != "":
		return n.Title
	case n.Kind == boardalert.KindStopped:
		return noReason
	}
	return untitled
}
