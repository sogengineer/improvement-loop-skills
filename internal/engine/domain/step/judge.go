//declscope:core

package step

import (
	"slices"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: why は次の依頼文と打ち切りの一覧にそのまま出るので、人の言葉の1文にする
type Verdict struct {
	decision domain.GateDecision
	closes   bool
	why      message.Text
	moved    string
	language message.Language
}

func (v Verdict) Decision() domain.GateDecision { return v.decision }
func (v Verdict) Closes() bool                  { return v.closes }
func (v Verdict) Why() string                   { return v.why.In(v.language) }

// WHY: 呼ばなければ Why は日本語を返す
func (v Verdict) In(l message.Language) Verdict {
	v.language = l
	return v
}

// WHY: 記録の行に WithMovedTree で付けないと、main の取り込みのやり直しが試行に数えられる
func (v Verdict) MovedTree() string { return v.moved }

const (
	verdictAdopt    = "adopt"
	verdictDefer    = "defer"
	missPurpose     = "purpose"
	stateDraft      = "draft"
	stateOpen       = "open"
	stateMerged     = "merged"
	stateClosed     = "closed"
	defectsPerTheme = 1
	reviewTrips     = 2
)

const (
	WhyPrePublish = "PR の前の検査が落ちた"
	WhyCI         = "CI が落ちた"
)

func pass(closes bool) Verdict { return Verdict{decision: domain.GatePass, closes: closes} }
func redo[T reason](why T) Verdict {
	return Verdict{decision: domain.GateRedo, why: textOf(why)}
}
func back[T reason](why T) Verdict {
	return Verdict{decision: domain.GateBack, why: textOf(why)}
}

// WHY: draft でない PR には取り込みしか押し上げられないので、直しへ戻さずにやり直し、上限で人に知らせる
func sendBack(f Facts) Verdict {
	if f.state == stateOpen {
		return redo(message.New("%s%s。直しを任せるなら、PR を draft に戻してから「もう一度」を選ぶ", "%s %s. To let the loop fix it, turn the PR back into a draft, then choose Retry", whyUndrafted, backReason(f.backWhy)))
	}
	return back(message.New("%s。直しの実装で通す", "%s. A fix implementation will get it through", backReason(f.backWhy)))
}

// WHY: 検査を通った木から変わったとき以外も数えない扱いにすると、試行の上限が効かない
func untested(f Facts, checked string) Verdict {
	if f.moved && f.tree != "" && checked != "" && f.tree != checked {
		return Verdict{decision: domain.GateRedo, why: whyMoved, moved: f.tree}
	}
	return redo(whyUnchecked)
}
func verdictOf[T reason](d domain.GateDecision, why T) Verdict {
	return Verdict{decision: d, why: textOf(why), closes: d == domain.GateAbandon}
}

func Judge(run domain.Run, p progress.Progress, facts Facts) Verdict {
	if facts.step != run.Step() {
		return redo(message.New("返答の事実が、このステップの物ではない", "The facts of the reply do not belong to this step"))
	}
	if facts.questions > 0 {
		return verdictOf(domain.GateAsk, message.New("人の判断が要る問いがある", "There is a question that needs a human decision"))
	}
	t, _ := p.LatestTheme(run.Target().Theme())
	switch run.Step() {
	case domain.StepIntake:
		return judgeIntake(facts)
	case domain.StepDesign:
		return judgeDesign(facts, t, p.Lane(t.Lane()).AnswerFor(domain.StepDesign))
	case domain.StepImplement:
		return judgeImplement(run, facts, t)
	case domain.StepCheck:
		return judgeCheck(facts, t.Undrafted())
	case domain.StepReview:
		return judgeReview(facts, t)
	case domain.StepAccept:
		return judgeAccept(facts, t)
	case domain.StepPublish:
		// WHY: 人が片付けた PR には何もしないので、衝突・戻す・断りより先に閉じる
		if facts.state == stateMerged || facts.state == stateClosed {
			return pass(true)
		}
		if progress.IsMainID(run.Target().Slice()) {
			return judgeMerge(facts, t.MergeOf(run.Target().Slice()))
		}
		return judgePublish(facts, t)
	case domain.StepRetro:
		if facts.metrics {
			return pass(true)
		}
		return redo(message.New("数字の表ができていない", "The table of figures has not been made"))
	}
	return redo(message.New("知らないステップ", "Unknown step"))
}

// WHY: 採用枠はテーマの数だが採否の前にテーマは無いので、人の要求の数と比べる
func IntakeWork(market, growth bool, requests, adoptCap int) (work []string) {
	for i, on := range [...]bool{adoptCap <= 0 || requests < adoptCap, market, growth} {
		if on && (i == 0 || len(work) > 0) {
			work = append(work, [...]string{"候補の洗い出し", "市場の調べ", "成長施策の要求票"}[i])
		}
	}
	return work
}

func judgeIntake(f Facts) Verdict {
	if len(f.requests) == 0 {
		return redo(message.New("要求が1件も無い。受け箱の要求と、読むものの「この周に足す要求」の仕事で作った要求を requests に並べる", "There are no requests. List in requests the ones from the request inbox and the ones made by the work for adding requests in this round"))
	}
	themes := map[string]bool{}
	for _, r := range f.requests {
		switch {
		case r.verdict == verdictAdopt && r.theme != "" && !strings.Contains(r.theme, "/"):
			themes[r.theme] = true
		case r.verdict == verdictDefer && r.reconsider != "":
		default:
			return redo(message.New("採否が欠けた要求か、採るのにテーマの名が無い（名に / は使えない）・見送るのに再び扱う条件が無い要求がある", "A request lacks a verdict, is adopted without a theme name (the name cannot contain /), or is deferred without a condition to reconsider it"))
		}
	}
	if f.adoptCap > 0 && len(themes) > f.adoptCap {
		return redo(message.New("採るテーマが採用枠を超えた（%d テーマ。採用枠は %d。要求でなくテーマの数で数える）", "Too many themes adopted (%d themes; the adoption quota is %d, counted in themes, not requests)", len(themes), f.adoptCap))
	}
	return pass(false)
}

// WHY: 検査した木が空のまま通すと、空の木どうしが一致して、確かめていない PR が通る
func judgeCheck(f Facts, undrafted bool) Verdict {
	switch {
	case f.tree == "":
		return redo(whyCheckedEmpty)
	case f.passed:
		return pass(false)
	case undrafted:
		return redo(message.New("%s選ばれた検査が落ちた。直しは人が行う", "%s The selected checks failed. A person has to fix them", whyUndrafted))
	}
	return back(message.New("選ばれた検査が落ちた", "The selected checks failed"))
}

func judgeDesign(f Facts, t progress.Theme, answered bool) Verdict {
	for _, m := range f.misses {
		if m == missPurpose && t.Human() {
			return verdictOf(domain.GateAsk, message.New("目的を崩す前提の外れがある（人の要求）", "A wrong premise breaks the purpose (a request from a person)"))
		}
		if m == missPurpose {
			return verdictOf(domain.GateAbandon, message.New("目的を崩す前提の外れがある（AI の要求）", "A wrong premise breaks the purpose (a request from an AI)"))
		}
	}
	switch {
	case len(f.misses) > 0:
		return redo("引用のずれた前提がある").paired(message.New("引用のずれた前提がある", "A premise misquotes its source"))
	case f.unusable > 0:
		return redo(message.New("受け入れの条件に、確かめ方の無い物か、id が steer- で始まる物（人の追加の指定の id）がある", "An acceptance criterion has no way to verify it, or its id starts with steer- (the ids of steering added by a person)"))
	case f.schemaChange && !answered:
		return redo(message.New("DB の形を変えるときは questions で人の承認を求める（答えの後は、問いを外して出し直す）", "To change the shape of the database, ask for approval in questions (after the answer, send the design again without the question)"))
	}
	if why := slicePlanFault(f.slices); why != (message.Text{}) {
		return redo(why)
	}
	for _, s := range f.slices {
		if t.SliceUsed(s.ID()) || progress.IsMainID(s.ID()) {
			return redo(message.New("前の設計で取り込んだスライスの id か、main の取り込みの名を使った（作り直すスライスには新しい id が要る）", "A slice id already merged under an earlier design, or the name of a main merge, was used (a redone slice needs a new id)"))
		}
	}
	return pass(false)
}

// WHY: 包みの取り込みと通過判定で、受け付ける申告の回の数え方がずれると、戻す回の直しが取り込まれない
func AcceptsDefect(defects int) bool { return defects < defectsPerTheme }

// WHY: 戻された後の直しを0件でやり直しにすると、環境の理由で落ちた検査を回し直せない
func judgeImplement(run domain.Run, f Facts, t progress.Theme) Verdict {
	slice := run.Target().Slice()
	fixing := t.Fix() != "" || progress.IsMainID(slice) || slice == "" && t.Steered()
	switch {
	case f.defect && AcceptsDefect(t.Defects()):
		return back(message.New("要件の誤りの申告があった", "An error in the requirements was reported"))
	case f.defect:
		return redo(message.New("要件の誤りの申告は1テーマに1回まで", "An error in the requirements can be reported only once per theme"))
	case f.commits == 0 && !fixing:
		return redo(message.New("コミットが無い", "There are no commits"))
	case f.conflicts > 0:
		return redo(whyNotMerged)
	case f.violation != "":
		return redo(message.New("%s\n%s", "%s\n%s", whyRules, f.violation))
	case len(f.guardRefused) > 0:
		return redo(message.New("%s\n%s", "%s\n%s", whyGuard, strings.Join(f.guardRefused, "\n")))
	}
	sliced := slice != "" && !progress.IsMainID(slice)
	declared, _ := t.SliceFiles(slice)
	for _, file := range f.files {
		if sliced && !Covers(declared, file) {
			return redo(message.New("スライスが宣言していないファイルを触った（前の試行の分も含む。宣言の外の変更を戻してからコミットする）。宣言の外の直しが要るなら、人に問わず、defect に要るファイルと訳を書く（設計へ戻る）", "Files the slice did not declare were touched (earlier attempts included; revert the changes outside the declaration, then commit). If a change outside the declaration is needed, do not ask a person: write the files and the reason in defect (the theme goes back to the design)"))
		}
	}
	if !f.merged {
		return redo(whyNotMerged)
	}
	return pass(sliced)
}

// WHY: 中の指摘だけなら2往復の後は通す。条件を満たさない指摘は通さず、試行の上限で人に上げる
func judgeReview(f Facts, t progress.Theme) Verdict {
	if f.named > 0 {
		return back(message.New("受け入れの条件を満たさない指摘が残っている", "Findings that fail an acceptance criterion remain"))
	}
	if f.high == 0 && (f.medium == 0 || t.ReviewBacks() >= reviewTrips) {
		return pass(false)
	}
	return back(message.New("中以上の指摘がある", "There are findings of medium or higher severity"))
}

// WHY: 返答の条件だけで通すと設計が決めた条件の確かめ残しが通るので、設計の条件も照らす
func judgeAccept(f Facts, t progress.Theme) Verdict {
	if f.unmet > 0 || len(f.met) == 0 {
		return back(message.New("満たさない受け入れの条件か、証拠の無い条件がある", "An acceptance criterion is not satisfied or has no evidence"))
	}
	for _, c := range t.Criteria() {
		if !slices.Contains(f.met, c) {
			return back(message.New("設計が決めた受け入れの条件に、確かめていない物がある", "Some acceptance criteria set by the design have not been verified"))
		}
	}
	return pass(false)
}

// WHY: CI を待つ間に人が draft を外すことがあるので、open も通す
func judgePublish(f Facts, t progress.Theme) Verdict {
	switch {
	case f.conflict:
		return back(whyConflicted)
	case f.backWhy != "":
		return sendBack(f)
	case f.refused != "":
		return redo(message.New("%s%s", "%s%s", whyUnpublished, f.refusal))
	case t.TreeChanged():
		return redo(whyUnchecked)
	case f.tree == "" || !t.Checked() || f.tree != t.CheckedTree():
		return untested(f, t.CheckedTree())
	case f.state != stateDraft && f.state != stateOpen:
		return redo(whyNoOpenPull)
	case !f.headMatches:
		return redo(whyHeadDiffers)
	}
	return pass(true)
}

func judgeMerge(f Facts, m progress.Merge) Verdict {
	switch {
	case f.conflict:
		return back(whyConflicted)
	case f.backWhy != "":
		return sendBack(f)
	case f.refused != "":
		return redo(message.New("%s%s", "%s%s", whyUnpublished, f.refusal))
	case m.TreeChanged():
		return redo(whyUnchecked)
	case f.tree == "" || f.tree != m.CheckedTree():
		return untested(f, m.CheckedTree())
	case f.state != stateDraft && f.state != stateOpen:
		return redo(whyNoOpenPull)
	case !f.headMatches:
		return redo(whyHeadDiffers)
	}
	return pass(true)
}

// WHY: スライスの id はレーンの名に使うので、/ を許すと別のレーンの形になる
func slicePlanFault(slices []progress.Slice) message.Text {
	if len(slices) == 0 {
		return message.New("スライスが無い", "There are no slices")
	}
	ids := map[string]progress.Slice{}
	for _, s := range slices {
		if _, dup := ids[s.ID()]; dup || s.ID() == "" || strings.Contains(s.ID(), "/") {
			return message.New("スライスの id が空か、重なるか、使えない字を含む", "A slice id is empty, duplicated, or contains a character that cannot be used")
		}
		ids[s.ID()] = s
	}
	for _, s := range slices {
		for _, n := range s.Needs() {
			if _, ok := ids[n]; !ok || reaches(ids, n, s.ID()) {
				return message.New("先行スライスが無いか、輪になっている", "A needed slice does not exist, or the needs form a cycle")
			}
		}
	}
	for i, a := range slices {
		for _, b := range slices[i+1:] {
			if !reaches(ids, a.ID(), b.ID()) && !reaches(ids, b.ID(), a.ID()) && overlaps(a.Files(), b.Files()) {
				return message.New("並列スライスの触るファイルが重なる", "Parallel slices touch the same files")
			}
		}
	}
	return message.Text{}
}

// WHY: 輪があっても止まるように、見た id を覚える
func reaches(ids map[string]progress.Slice, from, to string) bool {
	seen := map[string]bool{}
	stack := []string{from}
	for len(stack) > 0 {
		id := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if id == to {
			return true
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		stack = append(stack, ids[id].Needs()...)
	}
	return false
}

func overlaps(a, b []string) bool {
	return slices.ContainsFunc(a, func(x string) bool { return Covers(b, x) }) || slices.ContainsFunc(b, func(y string) bool { return Covers(a, y) })
}

// WHY: 通過判定・スライスの重なり・包みの取り込みの比べ方が食い違わないよう、この関数で比べる
func Covers(declared []string, file string) bool {
	return slices.ContainsFunc(declared, func(d string) bool { return d == file || strings.HasSuffix(d, "/") && strings.HasPrefix(file, d) })
}
