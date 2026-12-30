//go:build unix

//declscope:namespace reply

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/scenario/script"
)

// WHY: 本物の雛形が求める囲みの名と違うと、本物の loopctl の通しで返答が読まれない
const replyFence = "```loop-result"

//declscope:shared
func replyText(s script.Script, head script.Header, cwd, do string) (string, error) {
	if do == script.DoRefuse {
		return "返答の形を忘れた\n", nil
	}
	var out result.Step
	switch domain.StepID(head.Step) {
	case domain.StepIntake:
		source := "human"
		// WHY: 人の要求のままだと、前提の外れが打ち切りでなく問いになる
		if do == script.DoPremise {
			source = "ai"
		}
		out.Intake = &result.Intake{Requests: []result.Request{{ID: "request-1", Title: "保存を速くする", Source: source, Score: 80,
			Verdict: "adopt", Theme: s.Theme, Branch: s.Theme, Why: "保存を待たされる"}}}
		if s.Second != "" {
			out.Intake.Requests = append(out.Intake.Requests, result.Request{ID: "request-2", Title: "読み込みを速くする", Source: source, Score: 70,
				Verdict: "adopt", Theme: s.Second, Branch: s.Second, Why: "読み込みを待たされる"})
		}
	case domain.StepDesign:
		out.Design = replyDesign(do)
		out.Design.Document = head.Place
	case domain.StepImplement:
		files, err := replyCommit(cwd, head)
		if err != nil {
			return "", err
		}
		out.Implement = &result.Implement{Commits: []string{}, Files: []string{}, Handoff: result.Handoff{Files: files, CriteriaMet: []string{"criterion-1"}}}
	case domain.StepReview:
		out.Review = &result.Review{Findings: []result.Finding{}}
		if do == script.DoFinding {
			out.Review.Findings = []result.Finding{{ID: "finding-1", Severity: "medium", Location: "保存の手順", Evidence: "保存の前に読み直していない",
				Text: "保存の前に読み直す"}}
		}
	case domain.StepAccept:
		const evidence = "evidence-criterion-1.txt"
		err := os.WriteFile(filepath.Join(cwd, evidence), []byte(replySpoken(head, "動かして確かめた\n")), 0o600)
		if head.Place != "" {
			err = errors.Join(err, os.WriteFile(head.Place, []byte(replySpoken(head, replyPullBody)), 0o600))
		}
		if err != nil {
			return "", fmt.Errorf("証拠か本文を保存できない: %w", err)
		}
		out.Accept = &result.Accept{Criteria: []result.CriterionVerdict{{ID: "criterion-1", Verdict: "met", Evidence: evidence}}, PullBody: head.Place}
		for _, id := range head.Steers {
			out.Accept.Criteria = append(out.Accept.Criteria, result.CriterionVerdict{ID: id, Verdict: "met", Evidence: evidence})
		}
		if do == script.DoUnmet {
			out.Accept.Criteria[0].Verdict = "unmet"
		}
	case domain.StepRetro:
		out.Retro = &result.Retro{Metrics: "数字の表", Review: "振り返り"}
	default:
		return "", fmt.Errorf("偽のエージェントが知らないステップ %q", head.Step)
	}
	switch do {
	case script.DoAsk:
		out.Questions = []result.Question{replyQuestion("受け入れの条件を今の案のまま進めるか")}
	case script.DoSymbolAsk:
		out.Questions = []result.Question{replyQuestion("src/save.ts の 3f9a2c1 を戻すか")}
	}
	raw, err := json.MarshalIndent(out, "", " ")
	if err != nil {
		return "", fmt.Errorf("返答を作れない: %w", err)
	}
	return replySpoken(head, "済んだ\n\n"+replyFence+"\n"+string(raw)+"\n```\n"), nil
}

func replyDesign(do string) *result.Design {
	d := &result.Design{Premises: []result.Premise{{Claim: "保存は1回の書き込み"}},
		Criteria: []result.Criterion{{ID: "criterion-1", Text: "保存が1秒以内に終わる", Verify: "test"}},
		Slices: []result.SlicePlan{
			{ID: "s1", Title: "保存の口", Files: []string{"src/save.ts"}, Criteria: []string{"criterion-1"}},
			{ID: "s2", Title: "読み直し", Needs: []string{"s1"}, Files: []string{"src/load.ts"}, Criteria: []string{"criterion-1"}},
		}}
	if do == script.DoPremise {
		d.Premises[0].Miss = "purpose"
	}
	return d
}

func replyQuestion(title string) result.Question {
	return result.Question{ID: "question-1", Kind: "decision", Title: title, Premise: "受け入れの条件が2通りに読める",
		Choices:     []result.Choice{{ID: "keep", Label: "今のまま", Effect: "このまま進む"}, {ID: "change", Label: "変える", Effect: "設計を書き直す"}},
		Recommended: "keep", Why: "今の案で目的に届く"}
}

// WHY: 宣言の外のファイルを触ると、本物の loopctl の通過判定がスライスをやり直させる
func replyCommit(cwd string, head script.Header) ([]string, error) {
	files := head.Files
	if len(files) == 0 {
		target := head.Slice
		if target == "" {
			target = "fix"
		}
		entries, err := os.ReadDir(cwd)
		if err != nil {
			return nil, fmt.Errorf("作業の場所を読めない: %w", err)
		}
		files = []string{fmt.Sprintf("fake-%s-%d.txt", target, len(entries))}
	}
	for _, name := range files {
		path := filepath.Join(cwd, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, fmt.Errorf("偽の変更の置き場を作れない: %w", err)
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return nil, fmt.Errorf("偽の変更を書けない: %w", err)
		}
		_, werr := fmt.Fprintf(f, "偽の変更 %s %d\n", head.Lane(), head.Attempt)
		if cerr := f.Close(); werr == nil {
			werr = cerr
		}
		if werr != nil {
			return nil, fmt.Errorf("偽の変更を書けない: %w", werr)
		}
	}
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", replySpoken(head, "偽の変更 ") + head.Lane()}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = cwd
		if out, err := cmd.CombinedOutput(); err != nil {
			return nil, fmt.Errorf("git %v: %w: %s", args, err, out)
		}
	}
	return files, nil
}

var replyEnglish = strings.NewReplacer(replyPullBody, replyEnglishBody, "動かして確かめた", "Ran it", "済んだ", "Done", "偽の変更 ", "Fake change ",
	"保存を速くする", "Make saving faster", "保存を待たされる", "Saving keeps people waiting", "保存は1回の書き込み", "A save is one write",
	"保存が1秒以内に終わる", "A save ends within a second", "保存の口", "Saving", "読み直し", "Reading again",
	"数字の表", "Figures", "振り返り", "Retrospective")

func replySpoken(head script.Header, text string) string {
	if head.English {
		return replyEnglish.Replace(text)
	}
	return text
}

const replyEnglishBody = "## What this PR is about\nSaving is faster.\n<details><summary>Background and approach</summary>\nA save is now one write.\n</details>\n" +
	"<details><summary>What changes and what stays the same</summary>\nSaving gets faster.\n</details>\n## What to look at in review\nNothing in particular.\n" +
	"## How it was checked\nSaved a file and looked at it.\n## Findings left open\nNo findings are left open.\n"

// WHY: 本物の loopctl の PR の本文の検査に通る形なので、見出しを削ると落ちる
const replyPullBody = "## そもそもこの PR は何か\n保存を速くした。\n<details><summary>背景と直し方</summary>\n書き込みを1回にした。\n</details>\n" +
	"<details><summary>何が変わり、何が変わらないか</summary>\n保存が速くなる。\n</details>\n## レビューで見てほしいこと\n特にありません。\n## 動作確認\n操作して確かめた。\n## 残した指摘\n残した指摘はありません。\n"
