//declscope:core

package wrap

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

var languageJapanese = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}、。「」（）・]`)

// WHY: 記録の行を読み分ける頭の字は、英語のループでも日本語のまま書く
func languageInEnglish(t *testing.T, what, text string) {
	t.Helper()
	rest := text
	for _, head := range []string{ConflictRefusal, CIRefusal, PrePublishRefusal, ciUnfinished} {
		rest = strings.TrimPrefix(rest, head)
	}
	if rest == "" || languageJapanese.MatchString(rest) {
		t.Errorf("%s の英語に日本語が残るか、空: %q", what, text)
	}
}

func questionText(q result.Question) string {
	parts := make([]string, 0, 3+2*len(q.Choices))
	parts = append(parts, q.Title, q.Premise, q.Why)
	for _, c := range q.Choices {
		parts = append(parts, c.Label, c.Effect)
	}
	return strings.Join(parts, "|")
}

func TestTheQuestionsOfTheEngineAreAskedInTheLanguageOfTheLoop(t *testing.T) {
	ask := map[string]func(message.Language) result.Question{
		"ディスクの空きが足りず、作業の場所を作れない|空きは 1.0GB で、下限の 2GB を下回っている。このテーマの作業だけを止めていて、何も消していない。|ディスクを空けてから選ぶと、このテーマの続きから進む|もう一度|空きを測り直す。足りていれば進み、足りなければまたここで待つ": func(l message.Language) result.Question {
			return askSpace(l, 1e9, 2e9, nil)
		},
		"ディスクの空きを測れず、作業の場所を作れない|空きが下限の 2GB 以上あるかを確かめられなかった。このテーマの作業だけを止めていて、何も消していない。|ディスクを空けてから選ぶと、このテーマの続きから進む|もう一度|空きを測り直す。足りていれば進み、足りなければまたここで待つ": func(l message.Language) result.Question {
			return askSpace(l, 0, 2e9, errors.New("x"))
		},
		"main の検査が落ちている（基本の検証）|壊れた main の上に積まないよう、main の中身で検査を回したら落ちた。base: x|main が落ちたまま積むと、テーマの検査が main の落ちで止まる|main を直したので、もう一度回す|同じステップで基本の検証から回し直す|検査を飛ばして進める|このレーンでは、このステップが通るまで基本の検証を回さない": func(l message.Language) result.Question {
			return baselineQuestion(l, "base", errors.New("x"))
		},
	}
	for ja, q := range ask {
		if got := questionText(q(message.Japanese)); got != ja || questionText(q("")) != ja {
			t.Errorf("日本語の問いが変わった: %q（期待 %q）", got, ja)
		}
		languageInEnglish(t, ja, questionText(q(message.English)))
	}
}

func TestTheEnglishBaselineQuestionSaysWhichCheckFailedAndHowWithoutItsOutput(t *testing.T) {
	exited := message.Errorf("%s が落ちた（終了コード %w）: /tmp/x", "%s failed (exit code %w): /tmp/x", "base", CheckExitError(3))
	for want, q := range map[string]result.Question{
		"base failed with exit code 3. ": baselineQuestion(message.English, "base", exited),
		"base could not be run. ":        baselineQuestion(message.English, "base", errors.New("/tmp/x: not found")),
		"base failed. ":                  baselineQuestion(message.English, "base", nil),
	} {
		if !strings.Contains(q.Premise, want) || strings.Contains(q.Premise, "/tmp/x") {
			t.Errorf("問いの前提 %q（期待 %q、出力は載せない）", q.Premise, want)
		}
	}
}

func TestTheEnglishBaselineQuestionDoesNotSayMainIsBrokenWhenTheChecksCouldNotBeRun(t *testing.T) {
	failed := baselineQuestion(message.English, "base", message.Errorf("%w", "%w", CheckExitError(1)))
	unrun := baselineQuestion(message.English, "base", errors.New("x"))
	for _, said := range []string{"are failing", "and failed", "main is fixed", "a failing main"} {
		if strings.Contains(questionText(unrun), said) || !strings.Contains(questionText(failed), said) {
			t.Errorf("%q は、落ちたときだけの字:\n落ちた %s\n起こせない %s", said, questionText(failed), questionText(unrun))
		}
	}
	for _, said := range []string{"could not be run", "not known whether main passes", "The checks can run now, run again"} {
		if !strings.Contains(questionText(unrun), said) {
			t.Errorf("起こせないときの問いに %q が無い: %s", said, questionText(unrun))
		}
	}
	if unrun.Recommended != failed.Recommended || unrun.Choices[0].ID != failed.Choices[0].ID || unrun.Choices[1].ID != failed.Choices[1].ID {
		t.Errorf("選択肢の id か推す選択肢が違う: %+v", unrun)
	}
}

func TestTheReasonOfABranchThatDivergedIsInTheLanguageOfTheLoop(t *testing.T) {
	o := orderFor(domain.StepPublish)
	ja := "PR のブランチが、ループの手元と別々に進んだ（人が履歴を書き換えたか、公開前の直しがある間にコミットが足された）。手元のブランチ " +
		ThemeBranch(o) + " を PR に合わせてから「もう一度」を選ぶか、この PR を人が引き取る"
	for _, l := range []message.Language{message.Japanese, message.English} {
		r := newRig(checkedEntries("tree0"), nil, nil)
		r.deps.Language = l
		w := &work{d: r.deps, o: o, entries: checkedEntries("tree0"), branch: ThemeBranch(o), apart: true}
		if err := w.publish(context.Background()); err != nil {
			t.Fatal(err)
		}
		switch got := w.out.Result.Publish.Refused; {
		case l == message.English:
			languageInEnglish(t, "別々に進んだ", got)
		case got != ja:
			t.Errorf("日本語の字が変わった %q（期待 %q）", got, ja)
		}
	}
}

func TestTheReasonsAPullIsNotPublishedKeepTheirHeadAndAreOtherwiseInTheLanguageOfTheLoop(t *testing.T) {
	cases := map[string]struct {
		set  func(r *rig)
		head string
		ja   string
	}{
		"衝突":        {func(r *rig) { r.wt.conflicts = map[string][]string{"/w<-main": {"a.go", "b.go"}} }, ConflictRefusal, ConflictRefusal + "a.go・b.go"},
		"PR の前の検査":  {func(r *rig) { r.deps.PrePublish, r.chk.failing = prePR, map[string]bool{prePR: true} }, PrePublishRefusal, ""},
		"CI が落ちた":   {func(r *rig) { r.pub.ci = []shape.CIState{ciEnded(true, 1)} }, CIRefusal, ""},
		"CI が終わらない": {func(r *rig) { r.pub.ci = []shape.CIState{ciRunning()} }, ciUnfinished, ciUnfinished + "40 分待っても終わらない検査がある"},
	}
	for name, c := range cases {
		for _, l := range []message.Language{message.Japanese, message.English} {
			r := newRig(checkedEntries("tree0"), nil, nil)
			c.set(r)
			r.deps.Language = l
			got := published(t, r).Refused
			switch {
			case !strings.HasPrefix(got, c.head):
				t.Errorf("%s %s: 頭の字が無い %q", name, l, got)
			case l == message.English && name != "PR の前の検査":
				languageInEnglish(t, name, got)
			case l == message.Japanese && c.ja != "" && got != c.ja:
				t.Errorf("%s: 日本語の字が変わった %q（期待 %q）", name, got, c.ja)
			}
		}
	}
}

func TestTheReasonsAGuardIsNotAcceptedAreInTheLanguageOfTheLoop(t *testing.T) {
	broken := []guardTrial{{err: errors.New("x")}, {err: errors.New("x")}}
	passing, failing := []guardTrial{{passed: true}, {passed: true}}, []guardTrial{{}, {}}
	flaky := []guardTrial{{passed: true}, {}}
	for ja, why := range map[string]message.Text{
		"直した後の中身で回していない":                    guardVerdict(nil, nil),
		"直した後の中身で回せない（x）":                   guardVerdict(broken, nil),
		"直した後の中身で、同じ試験の結果が回すたびに違う（決定論的でない）": guardVerdict(flaky, nil),
		"直した後の中身で通らない":                      guardVerdict(failing, nil),
		"直す前の中身で回せない（x）":                    guardVerdict(passing, broken),
		"直す前の中身でも通る（直しを守っていない）":             guardVerdict(passing, passing),
		"直す前の中身で、同じ試験の結果が回すたびに違う（決定論的でない）":  guardVerdict(passing, flaky),
	} {
		if got := why.In(message.Japanese); got != ja {
			t.Errorf("日本語の理由が変わった: %q（期待 %q）", got, ja)
		}
		languageInEnglish(t, ja, why.In(message.English))
	}
	for _, reply := range [][]result.FindingReply{{{Finding: "f1", Action: "fixed", Evidence: "a.go"}}, nil} {
		r := guardRig(t, true, reply)
		r.deps.Language = message.English
		got := mustRun(t, r, orderFor(domain.StepImplement)).Result.Implement.GuardRefused
		if len(got) != 1 {
			t.Fatalf("理由 %q", got)
		}
		languageInEnglish(t, "ガード", got[0])
	}
	entries := []domain.Entry{highReview(t, 5)}
	languageInEnglish(t, "断り書き", guardNote(message.English, entries, "r1/t"))
}

func TestTheRefusalsMadeAfterReadingTheReplyAreInTheLanguageOfTheLoop(t *testing.T) {
	branch := `intake.requests[0].branch "add-x" は使われている（%s）。使っていない別の名にする`
	for ja, c := range map[string]struct {
		step domain.StepID
		rig  func() *rig
	}{
		`accept.criteria[0].evidence の場所 "none.txt" に証拠が無い（保存した証拠のファイルの場所だけを書く）`: {domain.StepAccept, func() *rig {
			return newRig(nil, &result.Step{Accept: &result.Accept{Criteria: []result.CriterionVerdict{{ID: "c", Verdict: "met", Evidence: "none.txt"}}}}, nil)
		}},
		strings.Replace(branch, "%s", "手元のブランチ", 1): {domain.StepIntake, func() *rig {
			r := intakeRig("add-x")
			r.wt.local = map[string]bool{"feature/add-x": true}
			return r
		}},
		strings.Replace(branch, "%s", "origin のブランチ", 1): {domain.StepIntake, func() *rig {
			r := intakeRig("add-x")
			r.wt.remote = map[string]bool{"feature/add-x": true}
			return r
		}},
	} {
		for _, l := range []message.Language{message.Japanese, message.English} {
			r := c.rig()
			r.deps.Language = l
			got := mustRun(t, r, orderFor(c.step)).Refusal
			if len(got) == 0 || l == message.Japanese && got[0] != ja {
				t.Fatalf("%s の断り %q（期待 %q）", l, got, ja)
			}
			if l == message.English {
				languageInEnglish(t, ja, strings.Join(got, "\n"))
			}
		}
	}
}

func TestTheMergeCommitsOfAnEnglishLoopAreInEnglish(t *testing.T) {
	r := newRig(nil, &result.Step{Implement: &result.Implement{}}, nil)
	r.deps.Language = message.English
	o := orderFor(domain.StepImplement)
	o.Slice = "s1"
	mustRun(t, r, o)
	if len(r.wt.messages) != 3 {
		t.Fatalf("取り込みの文: %v", r.wt.messages)
	}
	for at, said := range r.wt.messages {
		languageInEnglish(t, at, said)
	}
}

func TestARefusalToPublishIsShownInTheLanguageOfTheLoopWhileTheRecordKeepsItsWords(t *testing.T) {
	for _, refused := range []string{movedRefusal, ciUnfinished + "some checks have not finished after 40 minutes"} {
		shown := RefusalText(refused)
		if shown.In(message.Japanese) != refused {
			t.Errorf("日本語の理由が変わった: %q（期待 %q）", shown.In(message.Japanese), refused)
		}
		if en := shown.In(message.English); en == "" || languageJapanese.MatchString(en) {
			t.Errorf("英語の理由に日本語が残るか、空: %q", en)
		}
	}
	if other := RefusalText("exit 3"); other.In(message.Japanese) != "exit 3" || other.In(message.English) != "exit 3" {
		t.Errorf("出し口の断りの字が変わった: %+v", other)
	}
}

func TestTheReasonAnAgentFailedIsKeptForAnEnglishLoop(t *testing.T) {
	for l, want := range map[message.Language]string{message.English: "The agent failed: exit status 1", message.Japanese: "", "": ""} {
		r := newRig(nil, nil, nil)
		r.deps.Language = l
		r.ag.err = message.Errorf("エージェントが失敗した: %w", "The agent failed: %w", errors.New("exit status 1"))
		got := mustRun(t, r, orderFor(domain.StepReview))
		if got.Reason != domain.NoReply || strings.Join(got.Refusal, "\n") != want {
			t.Errorf("%q の結果: %s %q（期待 %q）", l, got.Reason, got.Refusal, want)
		}
	}
}

func TestTheErrorsOfTheStepAreInTheLanguageOfTheLoop(t *testing.T) {
	r := newRig(nil, nil, nil)
	r.wt.failMerge = errors.New("x")
	err := Run(context.Background(), r.deps, orderFor(domain.StepImplement))
	if err == nil || !languageJapanese.MatchString(message.FromError(err).In(message.Japanese)) {
		t.Fatalf("日本語の誤り: %v", err)
	}
	languageInEnglish(t, "取り込みの誤り", message.FromError(err).In(message.English))
	languageInEnglish(t, "準備の終了コード", message.FromError(notZeroExit(nil)).In(message.English))
	o := orderFor("nothing")
	languageInEnglish(t, "知らないステップ", message.FromError(Run(context.Background(), r.deps, o)).In(message.English))
}
