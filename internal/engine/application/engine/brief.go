//declscope:core

package engine

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/brief"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: 包みは最後の発言を返答として読むので、ファイルに書かせると返答が届かない
const replyPlace = "この会話の最後の発言"

type Briefs struct {
	templates brief.TemplateSource
	requests  string
	project   Project
	language  message.Language
}

func (b Briefs) WithLanguage(l message.Language) Briefs {
	b.language = l
	return b
}

func (b Briefs) WithProject(p Project) Briefs {
	b.project = p
	return b
}

func NewBriefs(templates brief.TemplateSource, requests string) Briefs {
	return Briefs{templates: templates, requests: requests}
}

func (b Briefs) Render(id domain.StepID, in wrap.BriefInputs) (string, error) {
	o := in.Order
	if id == domain.StepPublish {
		return pullBody(b.language, in), nil
	}
	given := GivenTo(id, o, in.Entries)
	var heard []result.Answer
	for _, h := range given.Answers {
		heard = append(heard, h.Answer)
	}
	inputs := brief.Inputs{Templates: b.templates, Round: o.Round, Theme: o.Theme, Slice: o.Slice, Attempt: o.Attempt,
		Documents: b.documents(id, in) + b.project.section(id), Answers: heard, Handoff: handoff(given.Handoff), Redo: redo(laneEnds(in.Entries, o.Lane)), Refused: refusedReply(in.Refused), ReplyPath: replyPlace, Quota: b.project.Quota,
		Decisions: decided(given.Decided), Language: b.language, FormalDir: in.FormalDir, Rules: b.project.Rules, Room: roomSection(in.Room, in.Entries, o.Lane)}
	if progress.IsMainID(o.Slice) {
		inputs.Slice = ""
	}
	if id == domain.StepImplement {
		inputs.Task = task(in)
		if b.project.Guarded && strings.HasPrefix(inputs.Task, reviewFixTask) {
			inputs.Task += "\n" + guardAsk
			if len(b.project.LintPaths) > 0 {
				inputs.Task += "\n" + fmt.Sprintf(lintAsk, strings.Join(b.project.LintPaths, "・"))
			}
		}
		if b.project.Decisions != "" && (len(in.Conflicts) > 0 || strings.HasPrefix(inputs.Task, conflictTask)) {
			inputs.Task += "\n" + renumberAsk
		}
		inputs.Task += rulesNotes(in)
	}
	if id == domain.StepDesign {
		inputs.Documents += "\n- 設計書を書く場所: " + DesignDocument(o)
	}
	if id == domain.StepAccept {
		left := wrap.LeftFindings(in.Entries, progress.ThemeLane(o.Round, o.Theme))
		inputs.Documents += "\n- PR の本文を書く場所: " + PullBodyDocument(o) + leftList(left, b.language)
	}
	if b.project.Decisions != "" && (id == domain.StepDesign || id == domain.StepImplement) {
		inputs.Documents += symbolTurn(in.Entries, o.Round, o.Theme)
	}
	return brief.Render(id, inputs)
}

// WHY: 置き場が散ると後のステップと PR の本文が無い文書を指すので、依頼文と返答の確かめで同じ場所を使う
func DesignDocument(o shape.Order) string {
	return loopDocument(o, "design")
}

func PullBodyDocument(o shape.Order) string { return loopDocument(o, "pull-body") }

func loopDocument(o shape.Order, name string) string {
	return filepath.Join(o.Loop, fmt.Sprintf("r%d-%s-%s.md", o.Round, wrap.LaneName(progress.ThemeLane(o.Round, o.Theme)), name))
}

func leftList(left []string, l message.Language) string {
	if len(left) == 0 {
		return "\n- 残した指摘: 無い"
	}
	heading := "残した指摘"
	if l == message.English {
		heading = "Findings left open"
	}
	return fmt.Sprintf("\n- 残した指摘（%d 件。本文の「%s」に、人の言葉で1件ずつ箇条で書く）:\n  - %s", len(left), heading, strings.Join(left, "\n  - "))
}

const conflictTask = "衝突を解く。"

const renumberAsk = "決定の記号が main の物と重なったら、この PR の記号を次の空きへ振り直し、引いている所も全部直す。"

// WHY: 並んで走るテーマが同じ決定の記号を使わないよう、テーマの並びの順で使う記号を分ける
func symbolTurn(entries []domain.Entry, round int, theme string) string {
	themes := progress.FoldWith(entries, Readings).Round(round).Themes()
	at := slices.Index(themes, theme) + 1
	if at == 0 {
		return ""
	}
	return fmt.Sprintf("\n- この周の %d テーマのうち %d 番目。決定の記号は、main の記録の最後の記号から %d 番目の空きを使い、2つ目からは %d ずつ飛ばす", len(themes), at, at, len(themes))
}

// WHY: 答えはそのステップが通るまで残す。ほかのステップの通過で外すと、問うた側が答えを知らずに走る
func answers(entries []domain.Entry, lane string, id domain.StepID) []Heard {
	if !progress.FoldWith(entries, nil).Lane(lane).AnswerFor(id) {
		return nil
	}
	byStep, list, asked := map[domain.StepID][]Heard{}, startedOnly(entries), -1
	for i, e := range list {
		switch {
		case e.Lane() != lane:
		case e.Kind() == domain.RunEnded && e.Decision() == domain.GateAsk:
			asked = i
		case e.Kind() == domain.RunEnded && e.Decision() == domain.GatePass:
			delete(byStep, e.Run().Step())
		case e.Kind() == domain.Answered && asked >= 0:
			var a result.Answer
			if json.Unmarshal([]byte(e.Answer()), &a) == nil {
				ask := list[asked]
				byStep[ask.Run().Step()] = append(byStep[ask.Run().Step()], Heard{Answer: a, Ask: ask})
			}
		}
	}
	return byStep[id]
}

func decided(list []Heard) string {
	out := make([]string, 0, len(list))
	for _, h := range list {
		if h.Steer > 0 {
			// WHY: 改行のまま載せると、人の文の行が依頼文の見出しや別の指示に読まれる
			lines := strings.FieldsFunc(h.Note, func(r rune) bool { return r == '\n' || r == '\r' })
			out = append(out, "- 人の追加の指定 "+progress.SteerID(h.Steer)+": "+strings.Join(lines, "\n  > "))
			continue
		}
		if h.Note != "" {
			out = append(out, "- 「もう一度」のときの人の指示: "+h.Note)
			continue
		}
		title, c := h.Chosen()
		choice := c.Label
		if c.ID != "" {
			choice += "（" + c.Effect + "）"
		}
		if h.Text != "" {
			choice += "。補足: " + h.Text
		}
		out = append(out, "- "+title+" → "+choice)
	}
	return strings.Join(out, "\n")
}

// WHY: 断られた操作は次もまた断られ、同じ断りが2回でテーマがエスカレーションになる。人を呼ばずに進むよう、別の道を取らせる
const deniedAdvice = "次の操作は権限かガードに断られた。同じ操作はまた断られるので、使わずに別の道で進める（どうしても要るなら、その旨を問いで返す）"

func redo(ends []domain.Entry) []string {
	if len(ends) == 0 {
		return nil
	}
	last := ends[len(ends)-1]
	if last.Decision() == domain.GatePass || last.Outcome() == domain.Deferred {
		return nil
	}
	why := fmt.Sprintf("前の試行は %s で終わった", last.Reason())
	if last.Decision() != "" {
		why = fmt.Sprintf("前の試行の通過判定は %s", last.Decision())
	}
	out := []string{why}
	if last.Reason() == domain.PermissionDenied {
		out = append(out, deniedAdvice)
	}
	for _, l := range strings.Split(last.Note(), "\n") {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}

// WHY: 依頼文に入りきらない返答を渡すと次の試行も落ち、「もう一度」でも抜けられない。長ければ頭だけ渡す
func refusedReply(o shape.Outcome) string {
	if o.Reply == "" {
		return ""
	}
	return fmt.Sprintf("断られた理由:\n- %s\n\n前の返答（長ければ、頭の3万字だけ）:\n\n%.30000s", strings.Join(o.Refusal, "\n- "), strings.TrimSpace(o.Reply))
}

func handoff(h *result.Handoff) string {
	if h == nil {
		return ""
	}
	return fmt.Sprintf("- 触ったファイル: %s\n- 満たした条件: %s\n- メモ: %s", orNone(h.Files), orNone(h.CriteriaMet), orText(h.Notes))
}

const ciFixTask = "CI の落ちの直し。落ちた検査を通す。コードのせいでない落ち（不安定なテストほか）なら、コミットせずに返す（次の公開で、落ちたジョブだけを回し直す）。\n"

const steerTask = "人の追加の指定の直し。スライスは全部取り込んである。下の指定を全部満たす。もう満たしている指定は直さず、handoff の notes にどこで満たしているかを書く（全部そうなら、コミットせずに返す）。"

const reviewFixTask = "レビューの直し。指摘ごとに直すか、証拠を付けて退ける（replies に書く）。"

const repeatedAsk = "今回の指摘が、下にある前の回までの指摘と同じ条件か同じ作りへの物なら（形が違っていても）、今回の穴だけを塞がない。穴が出続ける元の作りを、もっと単純な物に替えて、まとめて直す（この直しでは、設計と違う作りにしてよい。受け入れの条件・人が決めたこと・DB の形は変えず、依存も足さない）。それでは直せないときは、questions で人に問う（kind は repair）。replies に書くのは、上にある今回の指摘だけ。\n前の回までのレビューの中以上の指摘（新しい順。もう直した物も含む）:\n"

const guardAsk = "深刻度 high の指摘を直したら、直す前に落ち、直した後に通る試験を足してコミットし、その replies の guard に試験のファイル（file。リポジトリの根からの相対）と名（name）を書く。エンジンが同じ試験を、直す前と後の中身で2回ずつ回して確かめ、揃わなければ直したと数えない"

const lintAsk = "その指摘の形を静的に見つけられるなら、試験の代わりに（または加えて）、このプロジェクトの lint に規則を足してコミットし、replies の lint に規則の名（rule）と、足した規則と lint の設定のファイル（files。根からの相対）を書く。規則と設定は lint の場所（%s）の下に置く（スライスの files の外でも触ってよい。直す前の中身に重ねるのは、この場所だけ）。エンジンが設定の lint のコマンドを、直す前の中身（lint の場所だけを直した後の物にした物）と直した後の中身で2回ずつ回し、直す前に規則の名と直したコードのファイルの場所を出して落ち、直した後に通らなければ直したと数えない。静的に見つけられなければ guard に試験を書き、規則にしない訳を evidence に書く"

func task(in wrap.BriefInputs) string {
	o := in.Order
	given := GivenTo(domain.StepImplement, o, in.Entries)
	back := given.Back
	fromPublish := back == domain.StepPublish
	refused := lastOf(in.Entries, o.Lane, domain.StepPublish, refusal)
	text := "テーマを実装する。"
	switch {
	case fromPublish && strings.HasPrefix(refused, wrap.CIRefusal):
		text = ciFixTask + refused
	case fromPublish && strings.HasPrefix(refused, wrap.PrePublishRefusal):
		text = "PR の前の検査の後の直し。落ちた検査を通す。\n" + refused + wholeOutput(in, domain.StepPublish)
	case fromPublish:
		text = conflictTask + "main を取り込み、衝突したファイルを直す。\n" + refused
	case o.Slice != "":
		text = sliceTask(in.Entries, o.Lane, o.Slice)
	case len(given.Steers) > 0:
		text = steerTask + "\n" + decided(given.Steers)
	case back == domain.StepCheck:
		text = "検査の後の直し。落ちた検査を通す。\n" + lastOf(in.Entries, o.Lane, domain.StepCheck, failures) + wholeOutput(in, domain.StepCheck)
	case back == domain.StepReview:
		text = reviewFixTask + "\n" + lastOf(in.Entries, o.Lane, domain.StepReview, findings) + earlierFindings(in.Entries, o.Lane)
	case back == domain.StepAccept:
		text = "受け入れの後の直し。満たさない受け入れの条件を満たす。\n" + lastOf(in.Entries, o.Lane, domain.StepAccept, unmet)
	}
	if len(in.Conflicts) > 0 {
		from := "main"
		if o.Slice != "" {
			from += " とテーマのブランチ " + wrap.ThemeBranch(o)
		}
		text += "\n取り込みで衝突したファイル: " + strings.Join(in.Conflicts, "・") + "。手元で `git merge` を使って " + from + " を取り込んでよい（main は origin があれば origin の方）。衝突は " + from + " を取り込むマージコミットの中で解く（ほかのコミットを足さない）"
	}
	return text
}

func sliceTask(entries []domain.Entry, lane, slice string) string {
	theme := lane[:strings.LastIndex(lane, "/")]
	design, ok := LastResult(entries, theme, domain.StepDesign)
	if ok && design.Design != nil {
		for _, s := range design.Design.Slices {
			if s.ID == slice {
				return fmt.Sprintf("スライス %s（%s）を実装する。触るファイル: %s。満たす条件: %s", s.ID, s.Title, orNone(s.Files), orNone(s.Criteria))
			}
		}
	}
	return "スライス " + slice + " を実装する。"
}

func recorded(e domain.Entry, lane string, id domain.StepID) bool {
	return e.Kind() == domain.RunEnded && e.Lane() == lane && e.Run().Step() == id && e.Reason() == domain.ReplyRecorded
}

func lastRecorded(entries []domain.Entry, lane string, id domain.StepID) *domain.Entry {
	for i := len(entries) - 1; i >= 0; i-- {
		if recorded(entries[i], lane, id) {
			return &entries[i]
		}
	}
	return nil
}

func LastResult(entries []domain.Entry, lane string, id domain.StepID) (*result.Step, bool) {
	e := lastRecorded(entries, lane, id)
	if e == nil {
		return nil, false
	}
	return result.Decode(e.StepResult())
}

// WHY: 前の版で落ちた検査や、起こせなかった検査には出力のファイルが無いので、無いときの進め方も渡す
func wholeOutput(in wrap.BriefInputs, id domain.StepID) string {
	e := lastRecorded(in.Entries, in.Order.Lane, id)
	if e == nil {
		return ""
	}
	return "\n検査の出力（上の抜粋に原因が無いときに読む。大きい出力は末尾だけで、先頭を切ったことが頭の1行にある。ファイルが無ければ抜粋だけで進める。鍵が写りうるので、中身も場所も返答とコミットに写さない）: " + wrap.CheckOutput(in.Order, e.Token())
}

// WHY: 直前の指摘だけを渡すと、同じ作りの穴が続いていることが伝わらず、1つずつ塞いで上限に達する
func earlierFindings(entries []domain.Entry, lane string) string {
	out, ago := "", -1
	for i := len(entries) - 1; i >= 0; i-- {
		if !recorded(entries[i], lane, domain.StepReview) {
			continue
		}
		ago++
		if r, ok := result.Decode(entries[i].StepResult()); ago > 0 && ok && r.Review != nil {
			for _, f := range r.Review.Findings {
				if f.Severity != "low" {
					out += fmt.Sprintf("- %d回前 %s: %s\n", ago, f.Location, f.Text)
				}
			}
		}
	}
	if out == "" {
		return ""
	}
	// WHY: 回の数に上限が無いので、切らないと依頼文が入りきらず、直しの試行が全部落ちる
	return "\n" + repeatedAsk + strings.TrimSpace(fmt.Sprintf("%.10000s", out))
}

func lastOf(entries []domain.Entry, lane string, id domain.StepID, pick func(*result.Step) string) string {
	r, ok := LastResult(entries, lane, id)
	if !ok {
		return ""
	}
	return pick(r)
}

func failures(r *result.Step) string {
	if r.Check == nil {
		return ""
	}
	return r.Check.Failures
}

func refusal(r *result.Step) string {
	if r.Publish == nil {
		return ""
	}
	return r.Publish.Refused
}

func findings(r *result.Step) string {
	if r.Review == nil {
		return ""
	}
	var out []string
	for _, f := range r.Review.Findings {
		if f.Severity != "low" {
			out = append(out, fmt.Sprintf("- %s（%s）%s: %s\n  証拠: %s", f.ID, f.Severity, f.Location, f.Text, f.Evidence))
		}
	}
	return strings.Join(out, "\n")
}

func unmet(r *result.Step) string {
	if r.Accept == nil {
		return ""
	}
	var out []string
	for _, c := range r.Accept.Criteria {
		if c.Verdict != verdictMet {
			out = append(out, fmt.Sprintf("- %s: %s（理由と証拠: %s）", c.ID, c.Verdict, orText(c.Evidence)))
		}
	}
	return strings.Join(out, "\n")
}

func orNone(items []string) string {
	if len(items) == 0 {
		return "なし"
	}
	return strings.Join(items, "・")
}

func orText(text string) string {
	if strings.TrimSpace(text) == "" {
		return "なし"
	}
	return text
}
