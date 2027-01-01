//declscope:core

package step

import (
	"regexp"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

var languageJapanese = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}、。「」（）・]`)

func languageEnded(t *testing.T, lane string, id domain.StepID, d domain.GateDecision) domain.Entry {
	t.Helper()
	theme := "t"
	if id == domain.StepIntake {
		theme = ""
	}
	e, err := domain.NewJudgedEntry(domain.NewStamp(1, 1, lane, 1), domain.NewRun(id, domain.NewTarget(theme, ""), 1), d, false, "{}")
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func languageProgress(source string, entries ...domain.Entry) progress.Progress {
	return progress.FoldWith(entries, func(e domain.Entry) progress.Reading {
		if e.Run().Step() == domain.StepIntake {
			return progress.NewIntakeReading([]progress.Adopted{progress.NewAdopted("t", source)})
		}
		return progress.Reading{}
	})
}

func languageSlices(ids ...string) []progress.Slice {
	out := make([]progress.Slice, 0, len(ids))
	for _, id := range ids {
		out = append(out, progress.NewSlice(id, nil, []string{"x"}))
	}
	return out
}

func TestEveryReasonOfTheGateIsWrittenInTheLanguageOfTheLoop(t *testing.T) {
	none := progress.Theme{}
	themeOf := func(source string, entries ...domain.Entry) progress.Theme {
		intake := languageEnded(t, "r1", domain.StepIntake, domain.GatePass)
		found, _ := languageProgress(source, append([]domain.Entry{intake}, entries...)...).LatestTheme("t")
		return found
	}
	reported := themeOf("ai", languageEnded(t, "r1/t/a", domain.StepImplement, domain.GateBack))
	checked := themeOf("ai", domain.NewCheckRanEntry(domain.NewStamp(1, 1, "r1/t", 1), "go", "w1", true, 1, ""), languageEnded(t, "r1/t", domain.StepCheck, domain.GatePass))
	run := func(id domain.StepID, slice string) domain.Run {
		return domain.NewRun(id, domain.NewTarget("t", slice), 1)
	}
	sliced := run(domain.StepImplement, "a")
	request := func(verdict, theme string) Request { return NewRequest(verdict, theme, "") }
	design := func(misses []string, unusable int, plan []progress.Slice, schema bool) Facts {
		return NewDesignFacts(misses, unusable, plan, schema)
	}
	published := func(state string, head bool, tree, refused string, conflict bool) Facts {
		return NewPublishFacts(state, head, tree, refused, conflict)
	}
	const undrafted = "人が draft を外した PR なので、ループは中身を直さない（main の取り込みだけ続ける）。"
	for ja, v := range map[string]Verdict{
		"返答の事実が、このステップの物ではない": Judge(run(domain.StepIntake, ""), progress.Progress{}, NewCheckFacts(true, "")),
		"人の判断が要る問いがある":        Judge(run(domain.StepIntake, ""), progress.Progress{}, NewIntakeFacts(nil, 0).WithQuestions(1)),
		"数字の表ができていない":         Judge(run(domain.StepRetro, ""), progress.Progress{}, NewRetroFacts(false)),
		"要求が1件も無い。受け箱の要求と、読むものの「この周に足す要求」の仕事で作った要求を requests に並べる": judgeIntake(NewIntakeFacts(nil, 0)),
		"採否が欠けた要求か、採るのにテーマの名が無い（名に / は使えない）・見送るのに再び扱う条件が無い要求がある":   judgeIntake(NewIntakeFacts([]Request{request("adopt", "")}, 0)),
		"採るテーマが採用枠を超えた（2 テーマ。採用枠は 1。要求でなくテーマの数で数える）":               judgeIntake(NewIntakeFacts([]Request{request("adopt", "t"), request("adopt", "u")}, 1)),
		"検査した木が分からない":                    judgeCheck(NewCheckFacts(true, ""), false),
		undrafted + "選ばれた検査が落ちた。直しは人が行う": judgeCheck(NewCheckFacts(false, "w"), true),
		"選ばれた検査が落ちた":                     judgeCheck(NewCheckFacts(false, "w"), false),
		"目的を崩す前提の外れがある（人の要求）":            judgeDesign(design([]string{missPurpose}, 0, nil, false), themeOf("human"), false),
		"目的を崩す前提の外れがある（AI の要求）":          judgeDesign(design([]string{missPurpose}, 0, nil, false), none, false),
		"引用のずれた前提がある":                    judgeDesign(design([]string{"quote"}, 0, nil, false), none, false),
		"受け入れの条件に、確かめ方の無い物か、id が steer- で始まる物（人の追加の指定の id）がある": judgeDesign(design(nil, 1, nil, false), none, false),
		"DB の形を変えるときは questions で人の承認を求める（答えの後は、問いを外して出し直す）":   judgeDesign(design(nil, 0, nil, true), none, false),
		"スライスが無い": judgeDesign(design(nil, 0, nil, false), none, false),
		"スライスの id が空か、重なるか、使えない字を含む": judgeDesign(design(nil, 0, languageSlices("a/b"), false), none, false),
		"先行スライスが無いか、輪になっている":         judgeDesign(design(nil, 0, []progress.Slice{progress.NewSlice("a", []string{"z"}, nil)}, false), none, false),
		"並列スライスの触るファイルが重なる":          judgeDesign(design(nil, 0, languageSlices("a", "b"), false), none, false),
		"前の設計で取り込んだスライスの id か、main の取り込みの名を使った（作り直すスライスには新しい id が要る）": judgeDesign(design(nil, 0, languageSlices(domain.ThemeMainPrefix+"1"), false), none, false),
		"要件の誤りの申告があった":       judgeImplement(sliced, NewImplementFacts(0, nil, false, 0, true), none),
		"要件の誤りの申告は1テーマに1回まで": judgeImplement(sliced, NewImplementFacts(0, nil, false, 0, true), reported),
		"コミットが無い":            judgeImplement(run(domain.StepImplement, ""), NewImplementFacts(0, nil, true, 0, false), none),
		"テーマのブランチへ取り込めなかった":  judgeImplement(sliced, NewImplementFacts(1, nil, false, 1, false), none),
		"深刻度 high の指摘の直しのガード（試験の guard か lint の規則の lint）を受けなかった。直す前に落ち、直した後に通る試験か、直す前にだけ名を出す規則を足し、replies の guard か lint に書く\nf1": judgeImplement(sliced,
			NewImplementFacts(1, nil, true, 0, false).WithGuardRefused([]string{"f1"}), none),
		"スライスが宣言していないファイルを触った（前の試行の分も含む。宣言の外の変更を戻してからコミットする）。宣言の外の直しが要るなら、人に問わず、defect に要るファイルと訳を書く（設計へ戻る）": judgeImplement(sliced, NewImplementFacts(1, []string{"y"}, true, 0, false), none),
		"中以上の指摘がある":                                               judgeReview(NewReviewFacts(1, 0), none),
		"受け入れの条件を満たさない指摘が残っている":                                   judgeReview(NewReviewFacts(0, 1).WithNamed(1), none),
		"満たさない受け入れの条件か、証拠の無い条件がある":                                judgeAccept(NewAcceptFacts(nil, 1), none),
		"main の取り込みで衝突した":                                         judgePublish(published("draft", true, "", "", true), none),
		"CI が落ちた。直しの実装で通す":                                        judgePublish(published("draft", true, "", "", false).WithBack(WhyCI), none),
		"PR の前の検査が落ちた。直しの実装で通す":                                   judgeMerge(published("draft", true, "", "", false).WithBack(WhyPrePublish), progress.Merge{}),
		undrafted + "CI が落ちた。直しを任せるなら、PR を draft に戻してから「もう一度」を選ぶ": judgePublish(published("open", true, "", "", false).WithBack(WhyCI), none),
		"公開できなかった: x":                                             judgePublish(published("draft", true, "", "x", false), none),
		"今の木で検査が通っていない（main の取り込みで木が変われば、検査からやり直す）":               untested(published("draft", true, "w", "", false), ""),
		"main の取り込みで木が変わった。押し上げずに検査からやり直す（PR の公開の試行には数えない）":       untested(published("draft", true, "w", "", false).WithMoved(true), "v"),
		"開いている PR が無い":                                            judgePublish(published("", true, "w1", "", false), checked),
		"PR の先頭が手元と違う":                                            judgePublish(published("draft", false, "w1", "", false), checked),
	} {
		english := v.In(message.English).Why()
		if v.Why() != ja {
			t.Errorf("日本語の理由が変わった: %q（期待 %q）", v.Why(), ja)
		}
		if english == "" || languageJapanese.MatchString(english) {
			t.Errorf("%q の英語の理由: %q", ja, english)
		}
		if v.In(message.Japanese).Why() != v.Why() {
			t.Errorf("%q: 言語を言わない理由が日本語でない", ja)
		}
	}
}
