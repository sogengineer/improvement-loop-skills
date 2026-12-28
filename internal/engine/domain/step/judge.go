//declscope:core

package step

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: why は次の依頼文と打ち切りの一覧にそのまま出るので、人の言葉の1文にする
type Verdict struct {
	decision domain.GateDecision
	closes   bool
	why      string
	moved    string
}

func (v Verdict) Decision() domain.GateDecision { return v.decision }
func (v Verdict) Closes() bool                  { return v.closes }
func (v Verdict) Why() string                   { return v.why }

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

func pass(closes bool) Verdict { return Verdict{decision: domain.GatePass, closes: closes} }
func redo(why string) Verdict  { return Verdict{decision: domain.GateRedo, why: why} }
func back(why string) Verdict  { return Verdict{decision: domain.GateBack, why: why} }

const whyGuard = "深刻度 high の指摘の直しのガード（試験の guard か lint の規則の lint）を受けなかった。直す前に落ち、直した後に通る試験か、直す前にだけ名を出す規則を足し、replies の guard か lint に書く"

const whyNotMerged = "テーマのブランチへ取り込めなかった"

const (
	WhyPrePublish = "PR の前の検査が落ちた"
	WhyCI         = "CI が落ちた"
)

const whyUndrafted = "人が draft を外した PR なので、ループは中身を直さない（main の取り込みだけ続ける）。"

// WHY: draft でない PR には取り込みしか押し上げられないので、直しへ戻さずにやり直し、上限で人に知らせる
func sendBack(f Facts) Verdict {
	if f.state == stateOpen {
		return redo(whyUndrafted + f.backWhy + "。直しを任せるなら、PR を draft に戻してから「もう一度」を選ぶ")
	}
	return back(f.backWhy + "。直しの実装で通す")
}

const whyUnpublished = "公開できなかった: "

const whyMoved = "main の取り込みで木が変わった。押し上げずに検査からやり直す（PR の公開の試行には数えない）"

// WHY: 検査を通った木から変わったとき以外も数えない扱いにすると、試行の上限が効かない
func untested(f Facts, checked string) Verdict {
	if f.moved && f.tree != "" && checked != "" && f.tree != checked {
		return Verdict{decision: domain.GateRedo, why: whyMoved, moved: f.tree}
	}
	return redo("今の木で検査が通っていない（main の取り込みで木が変われば、検査からやり直す）")
}
func verdictOf(d domain.GateDecision, why string) Verdict {
	return Verdict{decision: d, why: why, closes: d == domain.GateAbandon}
}

func Judge(run domain.Run, p progress.Progress, facts Facts) Verdict {
	if facts.step != run.Step() {
		return redo("返答の事実が、このステップの物ではない")
	}
	if facts.questions > 0 {
		return verdictOf(domain.GateAsk, "人の判断が要る問いがある")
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
		return redo("数字の表ができていない")
	}
	return redo("知らないステップ")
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
		return redo("要求が1件も無い。受け箱の要求と、読むものの「この周に足す要求」の仕事で作った要求を requests に並べる")
	}
	themes := map[string]bool{}
	for _, r := range f.requests {
		switch {
		case r.verdict == verdictAdopt && r.theme != "" && !strings.Contains(r.theme, "/"):
			themes[r.theme] = true
		case r.verdict == verdictDefer && r.reconsider != "":
		default:
			return redo("採否が欠けた要求か、採るのにテーマの名が無い（名に / は使えない）・見送るのに再び扱う条件が無い要求がある")
		}
	}
	if f.adoptCap > 0 && len(themes) > f.adoptCap {
		return redo(fmt.Sprintf("採るテーマが採用枠を超えた（%d テーマ。採用枠は %d。要求でなくテーマの数で数える）", len(themes), f.adoptCap))
	}
	return pass(false)
}

// WHY: 検査した木が空のまま通すと、空の木どうしが一致して、確かめていない PR が通る
func judgeCheck(f Facts, undrafted bool) Verdict {
	switch {
	case f.tree == "":
		return redo("検査した木が分からない")
	case f.passed:
		return pass(false)
	case undrafted:
		return redo(whyUndrafted + "選ばれた検査が落ちた。直しは人が行う")
	}
	return back("選ばれた検査が落ちた")
}

func judgeDesign(f Facts, t progress.Theme, answered bool) Verdict {
	for _, m := range f.misses {
		if m == missPurpose && t.Human() {
			return verdictOf(domain.GateAsk, "目的を崩す前提の外れがある（人の要求）")
		}
		if m == missPurpose {
			return verdictOf(domain.GateAbandon, "目的を崩す前提の外れがある（AI の要求）")
		}
	}
	switch {
	case len(f.misses) > 0:
		return redo("引用のずれた前提がある")
	case f.unusable > 0:
		return redo("受け入れの条件に、確かめ方の無い物か、id が steer- で始まる物（人の追加の指定の id）がある")
	case f.schemaChange && !answered:
		return redo("DB の形を変えるときは questions で人の承認を求める（答えの後は、問いを外して出し直す）")
	}
	if why := slicePlanFault(f.slices); why != "" {
		return redo(why)
	}
	for _, s := range f.slices {
		if t.SliceUsed(s.ID()) || progress.IsMainID(s.ID()) {
			return redo("前の設計で取り込んだスライスの id か、main の取り込みの名を使った（作り直すスライスには新しい id が要る）")
		}
	}
	return pass(false)
}

// WHY: 戻された後の直しを0件でやり直しにすると、環境の理由で落ちた検査を回し直せない
func judgeImplement(run domain.Run, f Facts, t progress.Theme) Verdict {
	slice := run.Target().Slice()
	fixing := t.Fix() != "" || progress.IsMainID(slice) || slice == "" && t.Steered()
	switch {
	case f.defect && t.Defects() < defectsPerTheme:
		return back("要件の誤りの申告があった")
	case f.defect:
		return redo("要件の誤りの申告は1テーマに1回まで")
	case f.commits == 0 && !fixing:
		return redo("コミットが無い")
	case f.conflicts > 0:
		return redo(whyNotMerged)
	case len(f.guardRefused) > 0:
		return redo(whyGuard + "\n" + strings.Join(f.guardRefused, "\n"))
	}
	sliced := slice != "" && !progress.IsMainID(slice)
	declared, _ := t.SliceFiles(slice)
	for _, file := range f.files {
		if sliced && !Covers(declared, file) {
			return redo("スライスが宣言していないファイルを触った（前の試行の分も含む。宣言の外の変更を戻してからコミットする）")
		}
	}
	if !f.merged {
		return redo(whyNotMerged)
	}
	return pass(sliced)
}

// WHY: 中の指摘だけで戻し続けると試行の上限でエスカレーションになるので、2往復の後は通す
func judgeReview(f Facts, t progress.Theme) Verdict {
	if f.high == 0 && (f.medium == 0 || t.ReviewBacks() >= reviewTrips) {
		return pass(false)
	}
	return back("中以上の指摘がある")
}

// WHY: 返答の条件だけで通すと設計が決めた条件の確かめ残しが通るので、設計の条件も照らす
func judgeAccept(f Facts, t progress.Theme) Verdict {
	if f.unmet > 0 || len(f.met) == 0 {
		return back("満たさない受け入れの条件か、証拠の無い条件がある")
	}
	for _, c := range t.Criteria() {
		if !slices.Contains(f.met, c) {
			return back("設計が決めた受け入れの条件に、確かめていない物がある")
		}
	}
	return pass(false)
}

// WHY: CI を待つ間に人が draft を外すことがあるので、open も通す
func judgePublish(f Facts, t progress.Theme) Verdict {
	switch {
	case f.conflict:
		return back("main の取り込みで衝突した")
	case f.backWhy != "":
		return sendBack(f)
	case f.refused != "":
		return redo(whyUnpublished + f.refused)
	case t.TreeChanged():
		return redo("今の木で検査が通っていない（main の取り込みで木が変われば、検査からやり直す）")
	case f.tree == "" || !t.Checked() || f.tree != t.CheckedTree():
		return untested(f, t.CheckedTree())
	case f.state != stateDraft && f.state != stateOpen:
		return redo("開いている PR が無い")
	case !f.headMatches:
		return redo("PR の先頭が手元と違う")
	}
	return pass(true)
}

func judgeMerge(f Facts, m progress.Merge) Verdict {
	switch {
	case f.conflict:
		return back("main の取り込みで衝突した")
	case f.backWhy != "":
		return sendBack(f)
	case f.refused != "":
		return redo(whyUnpublished + f.refused)
	case m.TreeChanged():
		return redo("今の木で検査が通っていない（main の取り込みで木が変われば、検査からやり直す）")
	case f.tree == "" || f.tree != m.CheckedTree():
		return untested(f, m.CheckedTree())
	case f.state != stateDraft && f.state != stateOpen:
		return redo("開いている PR が無い")
	case !f.headMatches:
		return redo("PR の先頭が手元と違う")
	}
	return pass(true)
}

// WHY: スライスの id はレーンの名に使うので、/ を許すと別のレーンの形になる
func slicePlanFault(slices []progress.Slice) string {
	if len(slices) == 0 {
		return "スライスが無い"
	}
	ids := map[string]progress.Slice{}
	for _, s := range slices {
		if _, dup := ids[s.ID()]; dup || s.ID() == "" || strings.Contains(s.ID(), "/") {
			return "スライスの id が空か、重なるか、使えない字を含む"
		}
		ids[s.ID()] = s
	}
	for _, s := range slices {
		for _, n := range s.Needs() {
			if _, ok := ids[n]; !ok || reaches(ids, n, s.ID()) {
				return "先行スライスが無いか、輪になっている"
			}
		}
	}
	for i, a := range slices {
		for _, b := range slices[i+1:] {
			if !reaches(ids, a.ID(), b.ID()) && !reaches(ids, b.ID(), a.ID()) && overlaps(a.Files(), b.Files()) {
				return "並列スライスの触るファイルが重なる"
			}
		}
	}
	return ""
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
