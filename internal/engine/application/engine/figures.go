//declscope:core

package engine

import (
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/metrics"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	percent     = 100
	figuresNone = "—"
	stateMerged = "merged"
)

// WHY: 変更失敗率の直しは後の周で採るので、周で区切ると直しを数え落とす
func FiguresTableIn(entries []domain.Entry, round int, budget []string, l message.Language) string {
	rec, _ := domain.FoldRecord(entries)
	f := metrics.Count(entries, progress.FoldWith(entries, Readings), round)
	lines := []message.Text{
		message.New("## 周 %d の数字（記録から）", "## Figures for round %d (from the record)", round), message.New("", ""),
		message.New("| 記号 | 数字 | 値 |", "| ID | Figure | Value |"), message.New("|---|---|---|", "|---|---|---|"),
		row("N1", message.New("人が1度も触らずに PR まで行った割合", "Share that reached a PR with no human action"), ratio(f.Untouched(), f.Adopted())),
		row(message.New("N1 の横", "N1 side"), message.New("人が答えれば PR まで行った割合・答え待ち・起こし直し・再スケジュール",
			"Share that reached a PR once a person answered, awaiting answer, restarts, reschedules"),
			message.New("%s・答え待ち %d 件（%s）・起こし直し %d 回・再スケジュール %d 回", "%s, awaiting answer %d (%s), restarts %d, reschedules %d",
				ratio(f.AnsweredToPR(), f.Adopted()), f.Asks(), minutes(f.AnswerWait()), f.Restarts(), f.Reschedules())),
		row("N2", message.New("PR までの時間（テーマごとの中央値）と、周の合計の内訳（並んで走るので、和は中央値と比べない）",
			"Time to PR (median per theme) and the round total by part (runs overlap, so do not compare the sum with the median)"),
			message.New("中央値 %s（周の合計: 実行 %s・再スケジュール %s・答え待ち %s・エスカレーション %s）",
				"median %s (round total: running %s, reschedule %s, awaiting answer %s, escalation %s)",
				minutes(f.MedianToPR()), minutes(f.RunTime()), minutes(f.RescheduleWait()), minutes(f.AnswerWait()), minutes(f.EscalationWait()))),
		row("N3", message.New("機械の検査の時間", "Time spent in automated checks"),
			message.New("%s（うち全部を回した検査 %s）・同じ木で落ちた後に通った検査 %d 件", "%s (of which full checks %s), checks that passed after failing on the same tree %d",
				minutes(f.CheckTime()), minutes(f.HeavyCheckTime()), f.FlakySuspects())),
		row("N4", message.New("PR 1本あたりのトークン（モデルごと）", "Tokens per PR (by model)"), tokens(f)),
		row("N5", message.New("変更失敗率: マージした PR のうち、後で直しが要った割合（ループ全体）",
			"Change failure rate: share of merged PRs that later needed a fix (whole loop)"), remediatedShare(entries)),
		row("N6", message.New("問いの数と、答えまでの時間", "Questions and time to answer"), message.New("問い %d 件・答え %d 件・答えまで %s",
			"questions %d, answers %d, time to answer %s", f.Asks(), f.Answers(), minutes(f.AnswerWait()))),
		row("N7", message.New("複雑さの予算の使い具合", "Complexity budget usage"), budgetCell(budget)),
		row("N8", message.New("記録の欠け", "Gaps in the record"), message.New("トークンの欠け %d 行%s・寄せた読めない行 %d 行",
			"log entries missing tokens %d%s, unreadable log entries set aside %d", f.Gaps(), unmeasured(f), rec.UnreadableLines())),
		row("N9", message.New("オーナーの手間", "Owner effort"), message.New("PR %d 本・答え %d 件・人の指示 %d 件",
			"PRs %d, answers %d, instructions %d", f.PRs(), f.Answers(), f.Instructions())),
		row("N10", message.New("衝突を解く試行の割合", "Share of attempts that resolve conflicts"), ratio(f.ConflictTakeIns(), f.TakeIns())),
	}
	if value, ok := formalNoteFigure(entries, round); ok {
		lines = append(lines, row("N11", message.New("形式検証をした設計・しなかった設計・飛ばした設計", "Designs formally verified, not needed, or skipped"), value))
	}
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		out = append(out, line.In(l))
	}
	return strings.Join(out, "\n") + "\n"
}

func row(id any, what, value message.Text) message.Text {
	return message.New("| %s | %s | %s |", "| %s | %s | %s |", id, what, value)
}

func ratio(part, whole int) message.Text {
	if whole == 0 {
		return message.New("%s", "%s", figuresNone)
	}
	return message.New("%d%%（%d 件中 %d 件）", "%[1]d%% (%[3]d of %[2]d)", part*percent/whole, whole, part)
}

func minutes(s domain.Span) message.Text {
	return message.New("%d 分", "%d min", s/domain.Minute)
}

func dotted(parts []message.Text) message.Text {
	out := parts[0]
	for _, p := range parts[1:] {
		out = message.New("%s・%s", "%s, %s", out, p)
	}
	return out
}

func tokens(f metrics.Figures) message.Text {
	if len(f.Models()) == 0 {
		return message.New("%s", "%s", figuresNone)
	}
	parts := make([]message.Text, 0, len(f.Models()))
	for _, m := range f.Models() {
		per := f.Tokens(m)
		if f.PRs() > 0 {
			per /= int64(f.PRs())
		}
		name := message.New("%s", "%s", m)
		if m == "" {
			name = message.New("エンジン", "engine")
		}
		parts = append(parts, message.New("%s %d", "%s %d", name, per))
	}
	return dotted(parts)
}

func unmeasured(f metrics.Figures) message.Text {
	steps := f.UnmeasuredSteps()
	if len(steps) == 0 {
		return message.New("", "")
	}
	total, parts := 0, make([]message.Text, 0, len(steps))
	for _, id := range steps {
		total += f.Unmeasured(id)
		parts = append(parts, message.New("%s %d", "%s %d", id, f.Unmeasured(id)))
	}
	return message.New("（うち量の分からない実行 %d 行: %s）", " (of which runs with unknown usage %d: %s)", total, dotted(parts))
}

func budgetCell(lines []string) message.Text {
	if len(lines) == 0 {
		return message.New("数えていない", "not counted")
	}
	parts := make([]message.Text, 0, len(lines))
	for _, line := range lines {
		parts = append(parts, message.New("%s", "%s", line))
	}
	return dotted(parts)
}

func remediatedShare(entries []domain.Entry) message.Text {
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

//declscope:shared
func judgedResult(e domain.Entry, id domain.StepID) (*result.Step, bool) {
	if e.Kind() != domain.RunEnded || e.Run().Step() != id || e.Reason() != domain.ReplyRecorded {
		return nil, false
	}
	return result.Decode(e.StepResult())
}
