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
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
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
	formalRecheck  = "recheck"

	// WHY: 止めた後に設計を直して返す時間が要る。無いとリースが切れて試行ごと失う
	formalMargin = 10 * domain.Minute
)

type formalTurn struct {
	run     shape.Formal
	skip    string
	found   map[string]result.Counterexample
	proceed map[string]bool
	expired bool
	left    func() string
}

// WHY: 答えは問いの id しか持たないので、問うた前提を反例の順番そのものにして、字の一致で照らす
func (f *formalTurn) answered(order, choice string, ended map[domain.Reason]bool) {
	if _, known := f.found[order]; !known {
		f.found[order] = result.Counterexample{Order: order}
	}
	f.proceed[order] = choice == FormalProceed
	// WHY: 切れた・断られた跡で飛ばし続けると、人が調べ直すと答えても1度も調べない
	if !f.proceed[order] {
		clear(ended)
	}
}

// WHY: 飛ばした回の記録から反例が消えると、残した穴も直すと決めた穴も PR で読めない
func (f formalTurn) carried() (out []result.Counterexample) {
	for order, x := range f.found {
		switch {
		case f.proceed[order]:
			x.State = "accepted"
		case x.State != "fixed":
			x.State = "open"
		}
		out = append(out, x)
	}
	slices.SortFunc(out, func(a, b result.Counterexample) int { return strings.Compare(a.Order, b.Order) })
	return out
}

func formalPremise(e domain.Entry) string {
	r, ok := result.Decode(e.StepResult())
	if !ok {
		return ""
	}
	for _, q := range r.Questions {
		if q.ID == FormalQuestion {
			return strings.TrimSpace(q.Premise)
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
	f.found, f.proceed = map[string]result.Counterexample{}, map[string]bool{}
	turn, after := turnOf(w.entries, w.o.Lane)
	ended := map[domain.Reason]bool{}
	premise := ""
	for _, e := range w.entries[after:] {
		var a result.Answer
		switch {
		case e.Lane() != w.o.Lane:
		case e.Kind() == domain.RunEnded:
			ended[e.Reason()] = true
			if r, ok := result.Decode(e.StepResult()); ok && r.Design != nil && r.Design.FormalCheck != nil {
				// WHY: 問うた1つだけを覚えると、同時に見つかったほかの反例が次の返答から消えても気づけない
				for _, x := range r.Design.FormalCheck.Counterexamples {
					x.Order = strings.TrimSpace(x.Order)
					f.found[x.Order] = x
				}
			}
			if e.Decision() == domain.GateAsk {
				premise = formalPremise(e)
			}
		case e.Kind() == domain.Answered && json.Unmarshal([]byte(e.Answer()), &a) == nil:
			if a.Question == FormalQuestion && premise != "" {
				f.answered(premise, a.Choice, ended)
			}
		}
	}
	until := w.o.LeaseUntil.Add(-formalMargin)
	name := fmt.Sprintf("%s-%.6x-%d", LaneName(w.o.Lane), sha256.Sum256([]byte(w.o.Loop)), turn)
	f.left = func() string { return w.d.Formal.Left(ctx, name) }
	switch {
	case ended[domain.PermissionDenied]:
		f.skip = SkipDenied
	case ended[domain.LeaseExpired] || until <= w.d.Now():
		f.skip = SkipTimeLimit
	default:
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

func (f formalTurn) mismatched(c *result.FormalCheck) (out []message.Text) {
	listed := map[string]bool{}
	for _, x := range c.Counterexamples {
		order := strings.TrimSpace(x.Order)
		listed[order] = true
		if x.State == "accepted" && !f.proceed[order] {
			out = append(out, message.New("accepted の反例の order と同じ字を premise にした問い formal-check-left に、proceed と答えた記録が無い。open にして問う",
				"No one answered proceed to a question formal-check-left whose premise is exactly the order of an accepted counterexample. Mark it open and ask"))
		}
	}
	// WHY: 反例を書かずに済むと、直すと答えた穴が、直しも調べ直しも無しで実装へ進む
	for _, x := range f.carried() {
		if order := x.Order; c.Verdict == "not_needed" || !listed[order] {
			out = append(out, message.New("前に見つけた反例 %q が formal_check.counterexamples に無いか、verdict が not_needed。同じ order で残し、直して調べ直すか問う",
				"The counterexample %q that was found before is missing from formal_check.counterexamples, or the verdict is not_needed. Keep it with the same order, then fix and recheck or ask", order))
		}
	}
	return out
}

// WHY: エージェントの申告だけで受けると、流していない検査や残した穴が、調べて通ったことになる
func (w *work) judgeFormal(f formalTurn, res *result.Step) (out []string) {
	if res == nil || res.Design == nil {
		return nil
	}
	if f.skip != "" {
		reason := message.New("エンジンが飛ばした", "Skipped by the engine").In(w.d.Language)
		res.Design.FormalCheck = &result.FormalCheck{Verdict: "skipped", Skip: f.skip, Reason: reason, Counterexamples: f.carried()}
		w.keepUnreported(f, res.Design.FormalCheck)
		w.askLeft(res)
		// WHY: 飛ばす回の依頼文には形式検証の節が無く、反例の試験の条件が設計の書き直しで落ちる
		for _, t := range untestedExamples(res.Design) {
			out = append(out, t.In(w.d.Language))
		}
		return out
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
	for _, t := range f.mismatched(c) {
		say(t)
	}
	if c.Verdict != "checked" {
		switch {
		case c.Verdict == "skipped":
			w.keepUnreported(f, c)
		case f.left() != "":
			say(message.New("作業フォルダの out/ に反例の出力があるので、verdict を not_needed にできない",
				"out/ in the work folder has a counterexample, so the verdict cannot be not_needed"))
		}
		w.askLeft(res)
		return out
	}
	switch finished, passed := f.run.Outputs(c.Method); {
	case !finished:
		say(message.New("verdict が checked なのに、作業フォルダの out/ に method の検査が終わった出力が無いか、成功でも反例でもない出力（書き損じ・Lean の build の失敗）がある",
			"The verdict is checked, but out/ in the work folder has no finished output for the method, or has an output that is neither a pass nor a counterexample (a mistake in the spec, or a failed Lean build)"))
	// WHY: 残す反例の失敗した出力があると、同じ回の直しは確かめられないまま陰に隠れる
	case !passed && !has("open") && (has("fixed") || !has("accepted")):
		say(message.New("作業フォルダの out/ が全部は通っていないので、fixed の反例と、反例の無い checked は受けない。人が残すと答えた順番を仕様から除いて調べ直し、通った出力にする",
			"Not every output in out/ passed, so neither a fixed counterexample nor checked without counterexamples is accepted. Exclude the orderings a person chose to leave from the spec, check again and make every output pass"))
	}
	return out
}

// WHY: 反例が返答に載る前に止まった回は出力だけが残る。読まないと問いも無く実装へ進む
func (w *work) keepUnreported(f formalTurn, c *result.FormalCheck) {
	found := f.left()
	// WHY: 問う反例がほかにある回は、その答えの後の回でここを見る
	if found == "" || slices.ContainsFunc(c.Counterexamples, func(x result.Counterexample) bool { return x.State != "accepted" }) {
		return
	}
	order := message.New("機械が見つけ、返答に載る前に止まった反例（%s）", "A counterexample found by the machine but never reported (%s)", found).In(w.d.Language)
	if !slices.ContainsFunc(c.Counterexamples, func(x result.Counterexample) bool { return x.Order == order }) {
		c.Counterexamples = append(c.Counterexamples, result.Counterexample{Order: order, State: "open"})
	}
}

// WHY: 調べ直せない回に黙って載せると、直していない穴が実装へ進む。通すのは人が残すと答えた物だけ
func (w *work) askLeft(res *result.Step) {
	c := res.Design.FormalCheck
	at := slices.IndexFunc(c.Counterexamples, func(x result.Counterexample) bool { return x.State != "accepted" })
	// WHY: ほかの問いがある回はどのみち進まないので、人に届く問いを1つに保つ
	if c.Verdict != "skipped" || at < 0 || len(res.Questions) > 0 {
		return
	}
	say := func(t message.Text) string { return t.In(w.d.Language) }
	res.Questions = []result.Question{{
		ID: FormalQuestion, Kind: "decision",
		Title:   say(message.New("調べ直せていない反例を残して進めますか", "Go on with a counterexample that was not rechecked?")),
		Premise: strings.TrimSpace(c.Counterexamples[at].Order),
		Choices: []result.Choice{
			{ID: FormalProceed, Label: say(message.New("残して進める", "Leave it and go on")),
				Effect: say(message.New("この順番の穴を残すと PR に書いて実装へ進みます", "The PR says this ordering gap was left, and implementation starts"))},
			{ID: formalRecheck, Label: say(message.New("残さず、もう一度調べる", "Do not leave it, check again")),
				Effect: say(message.New("設計からやり直します。調べられなければ、また問います", "Redoes the design. If the check still cannot run, you are asked again"))},
		},
		Recommended: formalRecheck,
		Why:         say(message.New("直ったことを機械で確かめていないためです", "No machine has confirmed that it is fixed")),
	}}
}

func untestedExamples(d *result.Design) (out []message.Text) {
	for _, x := range d.FormalCheck.Counterexamples {
		known := slices.ContainsFunc(d.Criteria, func(c result.Criterion) bool { return c.ID == x.Criterion })
		held := slices.ContainsFunc(d.Slices, func(s result.SlicePlan) bool {
			return slices.Contains(s.Criteria, x.Criterion) && step.Covers(s.Files, x.Test)
		})
		if x.Criterion != "" && (!known || !held) {
			out = append(out, message.New("反例の試験の条件 %s が design.criteria に無いか、試験 %s がその条件を持つスライスの files に無い",
				"The criterion %s of a counterexample test is not in design.criteria, or the test %s is not in the files of a slice that has it", x.Criterion, x.Test))
		}
	}
	return out
}

// WHY: 宣言だけで通すと、性質の試験が書かれないまま、PR に試験で確かめたと載る
func (w *work) unwrittenFormalTests() (out []string, err error) {
	if w.o.Step != domain.StepImplement || w.o.Slice == "" || progress.IsMainID(w.o.Slice) {
		return nil, nil
	}
	tests := formalTests(w.entries, progress.ThemeLane(w.o.Round, w.o.Theme), w.o.Slice)
	if len(tests) == 0 {
		return nil, nil
	}
	// WHY: 前の設計の回で同じテーマが書いた試験は、このスライスの差に出ないので、main との差で見る
	changed, err := w.d.Worktree.ChangedSince(w.o.Cwd, w.mainHead)
	if err != nil {
		return nil, message.Errorf("触ったファイルを集められない: %w", "Cannot collect the touched files: %w", err)
	}
	for _, test := range tests {
		if !slices.Contains(changed, test) {
			out = append(out, message.New("形式検証の性質か反例の試験 %s を書いていない。試験を足してコミットする",
				"The test %s for a property or counterexample of the formal check was not written. Add the test and commit it", test).In(w.d.Language))
		}
	}
	return out, nil
}

// WHY: ほかのスライスの試験まで求めると、宣言の外を書けないスライスが通らなくなる
func formalTests(entries []domain.Entry, lane, slice string) (out []string) {
	var design *result.Design
	for _, e := range entries {
		r, ok := result.Decode(e.StepResult())
		if ok && r.Design != nil && e.Decision() == domain.GatePass && e.Lane() == lane {
			design = r.Design
		}
	}
	if design == nil || design.FormalCheck == nil {
		return nil
	}
	rows := slices.Clone(design.FormalCheck.Counterexamples)
	for _, x := range design.FormalCheck.Properties {
		rows = append(rows, result.Counterexample{Criterion: x.Criterion, Test: x.Test})
	}
	for _, s := range design.Slices {
		for _, x := range rows {
			if s.ID == slice && slices.Contains(s.Criteria, x.Criterion) && step.Covers(s.Files, x.Test) {
				out = append(out, x.Test)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
