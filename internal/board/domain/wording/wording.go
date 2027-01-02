//declscope:core

package wording

import (
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: 名前の無い値を元の字のまま出すと、記録の英語の値が画面に出る
var Unnamed = message.New("名前の無い状態", "Unnamed state")

var (
	UntitledQuestion = message.New("問いの中身を読めません", "Can't read the question")
	NoReconsider     = message.New("条件は書かれていません", "No condition given")
	AbandonedByYou   = message.New("あなたが「このテーマをやめる」を選んだ", "You chose “Abandon this theme”")
	AbandonedPremise = message.New("調べると、要求の前提がコードと違っていた", "The request's premise didn't match the code")
	AbandonedClosed  = message.New("PR がマージされずに閉じられた", "The PR was closed without merging")
	AbandonedOther   = message.New("続けられないと判定した", "Judged unable to continue")
)

var steps = map[domain.StepID]message.Text{
	domain.StepIntake: message.New("受け付け", "Intake"), domain.StepDesign: message.New("設計", "Design"),
	domain.StepImplement: message.New("実装", "Implement"), domain.StepCheck: message.New("検査", "Checks"),
	domain.StepReview: message.New("レビュー", "Review"), domain.StepAccept: message.New("受け入れの確かめ", "Acceptance"),
	domain.StepPublish: message.New("PR の公開", "Publish PR"), domain.StepRetro: message.New("ふり返り", "Retro"),
}

var reasons = map[domain.Reason]message.Text{
	domain.ReplyRecorded:    message.New("通過判定を通りませんでした。", "The gate didn't pass."),
	domain.ReplyRefused:     message.New("返答の形が決まりに合いませんでした。", "The reply didn't match the required shape."),
	domain.NoReply:          message.New("返答がありませんでした。", "There was no reply."),
	domain.LeaseExpired:     message.New("時間内に終わりませんでした。", "It didn't finish in time."),
	domain.RunnerGone:       message.New("ランナーが途中で落ちました。", "The runner crashed partway."),
	domain.UsageLimit:       message.New("使用量の上限に達しました。", "The usage limit was reached."),
	domain.ProviderDown:     message.New("AI につながりませんでした。", "Couldn't reach the AI."),
	domain.PermissionDenied: message.New("操作が許可されませんでした。", "An operation wasn't permitted."),
}

type text struct{ title, what message.Text }

var escalations = map[domain.EscalationCause]text{
	domain.RescheduleLimit: {message.New("待っても続けられません", "Waiting hasn't helped"),
		message.New("使用量の上限か通信の失敗で待つ時間が、上限を超えました。", "Waiting on the usage limit or network failures went past the limit.")},
	domain.RunTimeLimit: {message.New("時間がかかりすぎています", "This is taking too long"),
		message.New("このテーマの実行の時間が、上限を超えました。", "The run time of this theme went past the limit.")},
	domain.TokenLimit: {message.New("トークンを使いすぎています", "Too many tokens used"),
		message.New("このテーマのトークンが、上限を超えました。", "The tokens of this theme went past the limit.")},
	domain.ReviewLimit: {message.New("レビューの指摘が残っています", "Review findings remain"),
		message.New("直しても重い指摘が残り、直しの回数の上限に達しました。", "Severe findings remain after fixing, and the fix limit was reached.")},
	domain.Occupied: {message.New("前の実行が残っています", "A previous run is still alive"),
		message.New("前の実行のプログラムが、作業の場所で動いたままです。", "A program from the previous run is still running in the workspace.")},
	domain.RepeatedDenial: {message.New("同じ操作が断られ続けています", "The same operation keeps being refused"),
		message.New("許可されていない操作で、続けて止まりました。", "It stopped repeatedly on an operation that isn't permitted.")},
}

var stopped = message.New("続けられない問題が起きたので、止めました。", "Stopped because of a problem that can't be worked around.")

var loopStops = map[domain.EscalationCause]message.Text{
	domain.RestartBurst:    message.New("同じ失敗が短い間に続いたので、止めました。", "Stopped because the same failure repeated in a short time."),
	domain.PreflightDenied: message.New("始める前の点検で、要る操作が通りませんでした。", "A required operation failed the preflight check."),
	domain.RunTimeLimit:    message.New("エンジンが続けて動かなかったので、止めました。", "Stopped because the engine repeatedly failed to run."),
	domain.UnreadableLines: stopped,
}

const unnamedModel = "unnamed"

var models = []string{"Opus", "Sonnet", "Haiku", "Fable", "Codex", unnamedModel}

func Step(id domain.StepID, l message.Language) string { return named(steps, id, Unnamed).In(l) }

func Stop(cause domain.EscalationCause, l message.Language) string {
	return named(loopStops, cause, stopped).In(l)
}

func named[K comparable](table map[K]message.Text, key K, unnamed message.Text) message.Text {
	if name, ok := table[key]; ok {
		return name
	}
	return unnamed
}

// WHY: 返すのは集計の鍵。見せる字は ModelName で作り、言語で鍵が変わらないようにする
func Models() []string { return append([]string(nil), models...) }

func Model(name string) string {
	for _, family := range models[:len(models)-1] {
		if strings.Contains(strings.ToLower(name), strings.ToLower(family)) {
			return family
		}
	}
	return models[len(models)-1]
}

func ModelName(key string, l message.Language) string {
	if key == unnamedModel {
		return message.New("名前の無いモデル", "Unnamed model").In(l)
	}
	return key
}

type Stuck struct {
	cause  domain.EscalationCause
	step   domain.StepID
	reason domain.Reason
	tries  int
	ready  bool
	note   string
}

func (s Stuck) WithNote(note string) Stuck {
	s.note = note
	return s
}

// WHY: ready は draft を外した PR。取り違えると、直らない「もう一度」を勧める
func NewStuck(cause domain.EscalationCause, step domain.StepID, reason domain.Reason, tries int, ready bool) Stuck {
	return Stuck{cause: cause, step: step, reason: reason, tries: tries, ready: ready && step == domain.StepPublish && cause == domain.LimitReached}
}

func (s Stuck) Title(l message.Language) string {
	switch {
	case s.ready:
		return message.New("PR の検査が落ちて、進めません", "PR checks failed, so this can't continue").In(l)
	case s.cause == domain.LimitReached:
		return message.New("%sが通らず、進めません", "%s didn't pass, so this can't continue", named(steps, s.step, Unnamed)).In(l)
	}
	if t, ok := escalations[s.cause]; ok {
		return t.title.In(l)
	}
	return Unnamed.In(l)
}

func (s Stuck) What(l message.Language) string {
	switch {
	case s.ready:
		return message.New("%d回試しました。この PR は draft（下書き）を外してあるので、ループは中身を直しません。",
			"Attempts: %d. This PR is no longer a draft, so the loop won't change it.", s.tries).In(l)
	case s.cause == domain.LimitReached:
		return message.New("%d回試しました。%s", "Attempts: %d. %s", s.tries, reasons[s.reason]).In(l)
	case s.cause == domain.Occupied && s.note != "":
		return escalations[s.cause].what.In(l) + " " + s.note
	}
	return escalations[s.cause].what.In(l)
}

func (s Stuck) Retry(l message.Language) string {
	switch {
	case s.ready:
		return message.New("落ちた原因が残っていると、また止まります。先に PR を直してください。",
			"If the cause of the failure remains, it will stop again. Fix the PR first.").In(l)
	case s.cause == domain.Occupied:
		return message.New("残っているプログラムを終わらせてから、もう一度試してください。", "End the remaining program, then retry.").In(l)
	}
	return message.New("試した回数を0に戻して、同じステップから始めます。", "Resets the attempt count to 0 and starts from the same step.").In(l)
}
