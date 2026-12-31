//declscope:core

package engine

import (
	"fmt"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type Project struct {
	Summary, Persona, Value, RefactorRule, AgentsFile, Decisions, Requirements, Irreversible            string
	Consent, Terms, CommentRule, UIRules, DesignSystem, Verify, TestCommand, CheckCommand, BuildCommand string
	PrePublish, Publish                                                                                 string
	Axes, Legal, Market                                                                                 []Pair
	Areas, Observations                                                                                 []string
	Guarded                                                                                             bool
	LintPaths                                                                                           []string
	Work                                                                                                []string
	Quota                                                                                               int
	Rules                                                                                               string
}

type Pair struct {
	Name string
	Text string
}

type line struct{ label, value string }

// WHY: 軸の設定が無くても既定を入れる。空だと、雛形の言う「読むものにある軸」が無くなる
func (p Project) axes() []Pair {
	if len(p.Axes) > 0 {
		return p.Axes
	}
	persona := p.Persona
	if persona == "" {
		persona = "利用者"
	}
	var out []Pair
	if p.Value != "" {
		out = append(out, Pair{"事業の核", "この要求は、事業の核（" + p.Value + "）に直接関わるか"})
	}
	return append(out, Pair{"利用者の困りごと", persona + " は、どの場面で何に困り、それが減るか"})
}

func (p Project) section(id domain.StepID) string {
	var lines []line
	var tables []string
	product := []line{{"製品", p.Summary}, {"誰の困りごとか", p.Persona}, {"事業の核", p.Value}}
	switch id {
	case domain.StepIntake:
		lines = append(product, line{"この周に足す要求", orText(strings.Join(p.Work, "・"))}, line{"候補を探す範囲", strings.Join(p.Areas, "、")}, line{"観察の取り方", strings.Join(p.Observations, "、")},
			line{"リファクタリングの枠", p.RefactorRule})
		tables = append(tables, table("吟味の軸", "軸", "問い", p.axes()), table("市場の情報（分野ごとに見るもの）", "分野", "見るもの", p.Market))
	case domain.StepDesign:
		lines = append(product, line{"作業の指示", p.AgentsFile}, line{"決定の記録", p.Decisions}, line{"要件の置き場", p.Requirements},
			line{"取り消せない変更になりうるファイル（正規表現）", p.Irreversible}, line{"同意・開示の画面", p.Consent}, line{"利用条項を確かめた記録", p.Terms},
			line{"PR の前の検査", p.PrePublish}, line{"PR の出し口（スクリプト）", p.Publish})
		tables = append(tables, table("法務の観点", "観点", "問い", p.Legal))
	case domain.StepImplement:
		lines = []line{{"作業の指示", p.AgentsFile}, {"要件の置き場", p.Requirements}, {"コメントの基準", p.CommentRule},
			{"画面の設計原則", p.UIRules}, {"デザインシステム", p.DesignSystem}, {"1件のテストの回し方", p.TestCommand},
			{"検査", p.CheckCommand}, {"ビルド", p.BuildCommand}}
	case domain.StepReview:
		lines = []line{{"作業の指示", p.AgentsFile}, {"決定の記録", p.Decisions}}
	case domain.StepAccept:
		lines = []line{{"動かし方（アプリを動かして確かめるスキル）", p.Verify}, {"1件のテストの回し方", p.TestCommand}}
	}
	out := ""
	for _, l := range lines {
		if strings.TrimSpace(l.value) != "" {
			out += fmt.Sprintf("- %s: %s\n", l.label, l.value)
		}
	}
	out += strings.Join(tables, "")
	if out == "" {
		return ""
	}
	return "\n\n### プロジェクトの設定\n\n" + out
}

func table(title, head, text string, rows []Pair) string {
	if len(rows) == 0 {
		return ""
	}
	out := fmt.Sprintf("\n%s:\n\n| %s | %s |\n|---|---|\n", title, head, text)
	for _, r := range rows {
		out += fmt.Sprintf("| %s | %s |\n", r.Name, r.Text)
	}
	return out
}
