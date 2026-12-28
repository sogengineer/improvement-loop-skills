//declscope:core

package engine

import (
	"fmt"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/metrics"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	percent     = 100
	figuresNone = "—"
	stateMerged = "merged"
)

// WHY: 変更失敗率の直しは後の周で採るので、周で区切ると直しを数え落とす
func FiguresTable(entries []domain.Entry, round int, budget []string) string {
	rec, _ := domain.FoldRecord(entries)
	f := metrics.Count(entries, progress.FoldWith(entries, Readings), round)
	lines := []string{
		fmt.Sprintf("## 周 %d の数字（記録から）", round), "",
		"| 記号 | 数字 | 値 |", "|---|---|---|",
		row("N1", "人が1度も触らずに PR まで行った割合", ratio(f.Untouched(), f.Adopted())),
		row("N1 の横", "人が答えれば PR まで行った割合・答え待ち・起こし直し・再スケジュール",
			fmt.Sprintf("%s・答え待ち %d 件（%s）・起こし直し %d 回・再スケジュール %d 回", ratio(f.AnsweredToPR(), f.Adopted()), f.Asks(), minutes(f.AnswerWait()), f.Restarts(), f.Reschedules())),
		row("N2", "PR までの時間（テーマごとの中央値）と、周の合計の内訳（並んで走るので、和は中央値と比べない）",
			fmt.Sprintf("中央値 %s（周の合計: 実行 %s・再スケジュール %s・答え待ち %s・エスカレーション %s）", minutes(f.MedianToPR()), minutes(f.RunTime()),
				minutes(f.RescheduleWait()), minutes(f.AnswerWait()), minutes(f.EscalationWait()))),
		row("N3", "機械の検査の時間", fmt.Sprintf("%s（うち全部を回した検査 %s）", minutes(f.CheckTime()), minutes(f.HeavyCheckTime()))),
		row("N4", "PR 1本あたりのトークン（モデルごと）", tokens(f)),
		row("N5", "変更失敗率: マージした PR のうち、後で直しが要った割合（ループ全体）", remediatedShare(entries)),
		row("N6", "問いの数と、答えまでの時間", fmt.Sprintf("問い %d 件・答え %d 件・答えまで %s", f.Asks(), f.Answers(), minutes(f.AnswerWait()))),
		row("N7", "複雑さの予算の使い具合", budgetCell(budget)),
		row("N8", "記録の欠け", fmt.Sprintf("トークンの欠け %d 行・寄せた読めない行 %d 行", f.Gaps(), rec.UnreadableLines())),
		row("N9", "オーナーの手間", fmt.Sprintf("PR %d 本・答え %d 件・人の指示 %d 件", f.PRs(), f.Answers(), f.Instructions())),
		row("N10", "衝突を解く試行の割合", ratio(f.ConflictTakeIns(), f.TakeIns())),
	}
	return strings.Join(lines, "\n") + "\n"
}

func row(id, what, value string) string {
	return "| " + id + " | " + what + " | " + value + " |"
}

func ratio(part, whole int) string {
	if whole == 0 {
		return figuresNone
	}
	return fmt.Sprintf("%d%%（%d 件中 %d 件）", part*percent/whole, whole, part)
}

func minutes(s domain.Span) string {
	return fmt.Sprintf("%d 分", s/domain.Minute)
}

func tokens(f metrics.Figures) string {
	if len(f.Models()) == 0 {
		return figuresNone
	}
	parts := make([]string, 0, len(f.Models()))
	for _, m := range f.Models() {
		per := f.Tokens(m)
		if f.PRs() > 0 {
			per /= int64(f.PRs())
		}
		name := m
		if name == "" {
			name = "エンジン"
		}
		parts = append(parts, fmt.Sprintf("%s %d", name, per))
	}
	return strings.Join(parts, "・")
}

func budgetCell(lines []string) string {
	if len(lines) == 0 {
		return "数えていない"
	}
	return strings.Join(lines, "・")
}

func remediatedShare(entries []domain.Entry) string {
	merged := mergedPulls(entries)
	named := map[int]bool{}
	for _, e := range entries {
		r, ok := judgedResult(e, domain.StepIntake)
		if !ok || r.Intake == nil {
			continue
		}
		for _, q := range r.Intake.Requests {
			if q.Verdict == verdictAdopt && merged[q.Remediates] {
				named[q.Remediates] = true
			}
		}
	}
	return ratio(len(named), len(merged))
}

// WHY: マージされた PR の番号。マージは取り消せないので、どれか1つの結果が merged ならマージされた物とする
func mergedPulls(entries []domain.Entry) map[int]bool {
	out := map[int]bool{}
	for _, e := range entries {
		r, ok := judgedResult(e, domain.StepPublish)
		if ok && r.Publish != nil && r.Publish.Number > 0 && r.Publish.State == stateMerged {
			out[r.Publish.Number] = true
		}
	}
	return out
}

// WHY: PR の番号からテーマのレーンへ。マージ後の取り込みのレーンも同じ PR を返すので、番号で1つにする
func pullNumbers(entries []domain.Entry) map[int]string {
	out := map[int]string{}
	for _, e := range entries {
		r, ok := judgedResult(e, domain.StepPublish)
		if ok && r.Publish != nil && r.Publish.Number > 0 && out[r.Publish.Number] == "" {
			out[r.Publish.Number] = domain.ThemeOf(e.Lane())
		}
	}
	return out
}

func judgedResult(e domain.Entry, id domain.StepID) (*result.Step, bool) {
	if e.Kind() != domain.RunEnded || e.Run().Step() != id || e.Reason() != domain.ReplyRecorded {
		return nil, false
	}
	return result.Decode(e.StepResult())
}
