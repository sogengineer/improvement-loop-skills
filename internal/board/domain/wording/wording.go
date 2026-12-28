//declscope:core

package wording

import (
	"fmt"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: 名前の無い値を元の字のまま出すと、記録の英語が画面に出る
const Unnamed = "名前の無い状態"

const (
	UntitledQuestion = "問いの中身を読めません"
	NoReconsider     = "条件は書かれていません"
	AbandonedByYou   = "あなたが「このテーマをやめる」を選んだ"
	AbandonedPremise = "調べると、要求の前提がコードと違っていた"
	AbandonedClosed  = "PR がマージされずに閉じられた"
	AbandonedOther   = "続けられないと判定した"
)

var steps = map[domain.StepID]string{
	domain.StepIntake: "受け付け", domain.StepDesign: "設計", domain.StepImplement: "実装", domain.StepCheck: "検査",
	domain.StepReview: "レビュー", domain.StepAccept: "受け入れの確かめ", domain.StepPublish: "PR の公開", domain.StepRetro: "ふり返り",
}

var reasons = map[domain.Reason]string{
	domain.ReplyRecorded: "通過判定を通りませんでした。", domain.ReplyRefused: "返答の形が決まりに合いませんでした。",
	domain.NoReply: "返答がありませんでした。", domain.LeaseExpired: "時間内に終わりませんでした。",
	domain.RunnerGone: "ランナーが途中で落ちました。", domain.UsageLimit: "使用量の上限に達しました。",
	domain.ProviderDown: "AI につながりませんでした。", domain.PermissionDenied: "操作が許可されませんでした。",
}

type text struct{ title, what string }

var escalations = map[domain.EscalationCause]text{
	domain.RescheduleLimit: {"待っても続けられません", "使用量の上限か通信の失敗で待つ時間が、上限を超えました。"},
	domain.RunTimeLimit:    {"時間がかかりすぎています", "このテーマの実行の時間が、上限を超えました。"},
	domain.TokenLimit:      {"トークンを使いすぎています", "このテーマのトークンが、上限を超えました。"},
	domain.ReviewLimit:     {"レビューの指摘が残っています", "直しても重い指摘が残り、直しの回数の上限に達しました。"},
	domain.Occupied:        {"前の実行が残っています", "前の実行のプログラムが、作業の場所で動いたままです。"},
	domain.RepeatedDenial:  {"同じ操作が断られ続けています", "許可されていない操作で、続けて止まりました。"},
}

const stopped = "続けられない問題が起きたので、止めました。"

var loopStops = map[domain.EscalationCause]string{
	domain.RestartBurst:    "同じ失敗が短い間に続いたので、止めました。",
	domain.PreflightDenied: "始める前の点検で、要る操作が通りませんでした。",
	domain.RunTimeLimit:    "エンジンが続けて動かなかったので、止めました。",
	domain.UnreadableLines: stopped,
}

var models = []string{"Opus", "Sonnet", "Haiku", "Fable", "Codex", "名前の無いモデル"}

func Step(id domain.StepID) string { return named(steps, id, Unnamed) }

func Stop(cause domain.EscalationCause) string { return named(loopStops, cause, stopped) }

func named[K comparable](table map[K]string, key K, unnamed string) string {
	if name, ok := table[key]; ok {
		return name
	}
	return unnamed
}

func Models() []string { return append([]string(nil), models...) }

func Model(name string) string {
	for _, family := range models[:len(models)-1] {
		if strings.Contains(strings.ToLower(name), strings.ToLower(family)) {
			return family
		}
	}
	return models[len(models)-1]
}

type Stuck struct {
	cause  domain.EscalationCause
	step   domain.StepID
	reason domain.Reason
	tries  int
	ready  bool
}

// WHY: ready は draft を外した PR。取り違えると、直らない「もう一度」を勧める
func NewStuck(cause domain.EscalationCause, step domain.StepID, reason domain.Reason, tries int, ready bool) Stuck {
	return Stuck{cause: cause, step: step, reason: reason, tries: tries, ready: ready && step == domain.StepPublish && cause == domain.LimitReached}
}

func (s Stuck) Title() string {
	switch {
	case s.ready:
		return "PR の検査が落ちて、進めません"
	case s.cause == domain.LimitReached:
		return Step(s.step) + "が通らず、進めません"
	}
	if t, ok := escalations[s.cause]; ok {
		return t.title
	}
	return Unnamed
}

func (s Stuck) What() string {
	switch {
	case s.ready:
		return fmt.Sprintf("%d回試しました。この PR は draft（下書き）を外してあるので、ループは中身を直しません。", s.tries)
	case s.cause == domain.LimitReached:
		return fmt.Sprintf("%d回試しました。%s", s.tries, reasons[s.reason])
	}
	return escalations[s.cause].what
}

func (s Stuck) Retry() string {
	switch {
	case s.ready:
		return "落ちた原因が残っていると、また止まります。先に PR を直してください。"
	case s.cause == domain.Occupied:
		return "残っているプログラムを終わらせてから、もう一度試してください。"
	}
	return "試した回数を0に戻して、同じステップから始めます。"
}
