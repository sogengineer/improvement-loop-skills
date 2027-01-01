//declscope:core

package engine

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: wrap.LeftOf は PR の本文に残す指摘で、退けた物も含み回数を持たないので流用しない
type FixFinding struct {
	result.Finding
	Streak int
}

// WHY: 依頼文と Board が同じ選び方を使う。別々に選ぶと、渡していない指摘を渡したと見せる
func FixFindings(entries []domain.Entry, lane string) []FixFinding {
	var reviews [][]result.Finding
	for i := len(entries) - 1; i >= 0; i-- {
		if !recorded(entries[i], lane, domain.StepReview) {
			continue
		}
		if r, ok := result.Decode(entries[i].StepResult()); ok && r.Review != nil {
			reviews = append(reviews, r.Review.Findings)
		}
	}
	if len(reviews) == 0 {
		return nil
	}
	var out []FixFinding
	for _, f := range reviews[0] {
		if f.Weight() != severityLow {
			out = append(out, FixFinding{Finding: f})
		} else if n := lowStreak(f, reviews[1:]); n > 1 {
			out = append(out, FixFinding{Finding: f, Streak: n})
		}
	}
	return out
}

// WHY: id は回ごとに付け直され、行は直しでずれるので、指すファイルで同じ指摘を見分ける
func lowStreak(f result.Finding, earlier [][]result.Finding) int {
	longest := 0
	// WHY: 場所をまとめて照合すると、別々のファイルの回を継ぎ足して、続いた回数を多く数える
	for _, file := range places(f.Location) {
		same := func(g result.Finding) bool {
			return g.Weight() == severityLow && slices.Contains(places(g.Location), file)
		}
		n := 1
		for _, review := range earlier {
			if !slices.ContainsFunc(review, same) {
				break
			}
			n++
		}
		longest = max(longest, n)
	}
	return longest
}

func places(location string) []string {
	var files []string
	for _, word := range strings.FieldsFunc(location, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune("・、,", r) }) {
		file, _, _ := strings.Cut(word, ":")
		letter := strings.ContainsFunc(file, func(r rune) bool { return r < unicode.MaxASCII && unicode.IsLetter(r) })
		if letter && strings.ContainsAny(file, "./") {
			files = append(files, file)
		}
	}
	if whole := strings.TrimSpace(location); len(files) == 0 && whole != "" {
		return []string{whole}
	}
	return files
}

func findings(entries []domain.Entry, lane string) string {
	list := FixFindings(entries, lane)
	out := make([]string, 0, len(list))
	for _, f := range list {
		severity := f.Weight()
		if f.Streak > 1 {
			severity = fmt.Sprintf("low。同じファイルへの低の指摘が %d 回続いた", f.Streak)
		}
		line := fmt.Sprintf("- %s（%s）%s: %s\n  証拠: %s", f.ID, severity, f.Location, f.Text, f.Evidence)
		if f.Names() {
			line += "\n  満たさない受け入れの条件: " + strings.Join(strings.Fields(f.Criterion), " ")
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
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
				if f.Weight() != "low" {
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
