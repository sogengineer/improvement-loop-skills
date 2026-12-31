//declscope:core

package step

import "github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"

// WHY: 変異の表が字で探す理由は文字列のまま書くので、理由を作る関数は文字列と組の両方を受ける
type reason interface{ string | message.Text }

func textOf[T reason](why T) message.Text {
	if t, ok := any(why).(message.Text); ok {
		return t
	}
	return message.New("%s", "%s", any(why))
}

func (v Verdict) paired(why message.Text) Verdict {
	v.why = why
	return v
}

// WHY: 戻る理由の定数はコードが比べる字なので日本語のまま残し、人に見せる所で組にする
func backReason(why string) message.Text {
	switch why {
	case WhyPrePublish:
		return message.New("PR の前の検査が落ちた", "The check before the PR failed")
	case WhyCI:
		return message.New("CI が落ちた", "CI failed")
	}
	return textOf(why)
}

var (
	whyGuard = message.New("深刻度 high の指摘の直しのガード（試験の guard か lint の規則の lint）を受けなかった。直す前に落ち、直した後に通る試験か、直す前にだけ名を出す規則を足し、replies の guard か lint に書く",
		"The guard for a high-severity fix (a test in guard or a lint rule in lint) was not accepted. Add a test that fails before the fix and passes after it, or a rule that reports only before the fix, and write it in guard or lint of replies")
	whyNotMerged = message.New("テーマのブランチへ取り込めなかった", "Could not merge into the theme branch")
	whyRules     = message.New("決まりのコマンドが落ちた。違反を直してコミットする", "The rules command failed. Fix the violations and commit")
	whyUndrafted = message.New("人が draft を外した PR なので、ループは中身を直さない（main の取り込みだけ続ける）。",
		"Someone marked the PR ready for review, so the loop does not change its contents (it only keeps merging main).")
	whyUnpublished  = message.New("公開できなかった: ", "Could not publish: ")
	whyMoved        = message.New("main の取り込みで木が変わった。押し上げずに検査からやり直す（PR の公開の試行には数えない）", "Merging main changed the tree. Nothing is pushed and the work restarts from the checks (not counted as a publish attempt)")
	whyUnchecked    = message.New("今の木で検査が通っていない（main の取り込みで木が変われば、検査からやり直す）", "The checks have not passed on the current tree (when merging main changes the tree, the checks run again)")
	whyConflicted   = message.New("main の取り込みで衝突した", "Merging main caused a conflict")
	whyNoOpenPull   = message.New("開いている PR が無い", "There is no open PR")
	whyHeadDiffers  = message.New("PR の先頭が手元と違う", "The head of the PR differs from the local one")
	whyCheckedEmpty = message.New("検査した木が分からない", "The checked tree is unknown")
)
