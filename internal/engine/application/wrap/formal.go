//declscope:core

package wrap

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	SkipNoPlugin  = "no_plugin"
	SkipNoDocker  = "no_docker"
	SkipCollision = "collision"
	SkipDenied    = "denied"
	SkipTimeLimit = "time_limit"

	// WHY: 返答の形の確かめと答えの照らしが同じ問いを指すので、字を1か所に置く
	FormalQuestion = "formal-check-left"
	FormalProceed  = "proceed"

	// WHY: 止めた後に設計を直して返す時間が要る。無いとリースが切れて試行ごと失う
	formalMargin = 10 * domain.Minute
)

type formalTurn struct {
	run     shape.Formal
	skip    string
	answers []formalAnswer
	expired bool
}

// WHY: 答えは問いの id しか持たないので、どの反例への答えかは、問うた前提の文で照らす
type formalAnswer struct {
	premise string
	proceed bool
}

func (f formalTurn) allows(order string) (ok bool) {
	for _, a := range f.answers {
		if strings.Contains(a.premise, order) {
			ok = a.proceed
		}
	}
	return ok
}

func formalPremise(e domain.Entry) string {
	r, ok := result.Decode(e.StepResult())
	if !ok {
		return ""
	}
	for _, q := range r.Questions {
		if q.ID == FormalQuestion {
			return q.Premise
		}
	}
	return ""
}

// WHY: 通ったか戻された所で設計の回が替わる。問いと差し戻しでは、前の出力と答えを引き継ぐ
func turnOf(entries []domain.Entry, lane string) (token int64, after int) {
	for i, e := range entries {
		if e.Lane() == lane && e.Kind() == domain.RunEnded && (e.Decision() == domain.GatePass || e.Decision() == domain.GateBack) {
			token, after = e.Token(), i+1
		}
	}
	return token, after
}

// WHY: 断られた後や切れた後に同じ調べを繰り返すと、同じ終わりが2回になりテーマがエスカレーションになる
func (w *work) openFormal(ctx context.Context) (f formalTurn) {
	if w.d.Formal == nil || w.o.Step != domain.StepDesign {
		return f
	}
	turn, after := turnOf(w.entries, w.o.Lane)
	ended := map[domain.Reason]bool{}
	premise := ""
	for _, e := range w.entries[after:] {
		var a result.Answer
		switch {
		case e.Lane() != w.o.Lane:
		case e.Kind() == domain.RunEnded:
			ended[e.Reason()] = true
			if e.Decision() == domain.GateAsk {
				premise = formalPremise(e)
			}
		case e.Kind() == domain.Answered && json.Unmarshal([]byte(e.Answer()), &a) == nil:
			if a.Question == FormalQuestion && premise != "" {
				f.answers = append(f.answers, formalAnswer{premise: premise, proceed: a.Choice == FormalProceed})
			}
		}
	}
	until := w.o.LeaseUntil.Add(-formalMargin)
	switch {
	case ended[domain.PermissionDenied]:
		f.skip = SkipDenied
	case ended[domain.LeaseExpired] || until <= w.d.Now():
		f.skip = SkipTimeLimit
	default:
		name := fmt.Sprintf("%s-%.6x-%d", LaneName(w.o.Lane), sha256.Sum256([]byte(w.o.Loop)), turn)
		f.run, f.skip = w.d.Formal.Open(ctx, w.o.Cwd, name, until)
	}
	return f
}

func (f *formalTurn) watch(agent func()) {
	if f.run.Watch == nil {
		agent()
		return
	}
	f.expired = f.run.Watch(agent)
}

func (w *work) checkOf(f formalTurn) func(domain.StepID, string) (*result.Step, []string) {
	switch {
	case f.skip != "":
		return w.d.CheckSkipped
	case f.run.Dir != "":
		return w.d.CheckFormal
	}
	return w.d.CheckReply
}

// WHY: エージェントの申告だけで受けると、流していない検査や残した穴が、調べて通ったことになる
func (w *work) judgeFormal(f formalTurn, res *result.Step) (out []string) {
	if res == nil || res.Design == nil {
		return nil
	}
	if f.skip != "" {
		reason := message.New("エンジンが飛ばした", "Skipped by the engine").In(w.d.Language)
		res.Design.FormalCheck = &result.FormalCheck{Verdict: "skipped", Skip: f.skip, Reason: reason}
		return nil
	}
	c := res.Design.FormalCheck
	if f.run.Dir == "" || c == nil {
		return nil
	}
	if f.expired && c.Verdict == "checked" {
		c.Verdict, c.Skip = "skipped", SkipTimeLimit
	}
	say := func(t message.Text) { out = append(out, t.In(w.d.Language)) }
	has := func(state string) bool {
		return slices.ContainsFunc(c.Counterexamples, func(x result.Counterexample) bool { return x.State == state })
	}
	for _, x := range c.Counterexamples {
		if x.State == "accepted" && !f.allows(x.Order) {
			say(message.New("accepted の反例の order を premise に書いた問い formal-check-left に、proceed と答えた記録が無い。open にして問う",
				"No one answered proceed to a question formal-check-left whose premise has the order of an accepted counterexample. Mark it open and ask"))
		}
	}
	if c.Verdict != "checked" {
		return out
	}
	switch finished, passed := f.run.Outputs(); {
	case !finished:
		say(message.New("verdict が checked なのに、作業フォルダの out/ に検査が終わった出力が無い",
			"The verdict is checked, but out/ in the work folder has no output of a finished check"))
	case !passed && !has("open") && !has("accepted"):
		say(message.New("残した反例が無いのに、作業フォルダの out/ に通った出力が無い",
			"No counterexample is left, but out/ in the work folder has no output of a passed check"))
	}
	return out
}
