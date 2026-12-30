//declscope:core

package engine

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestFiguresCountTheDesignsByWhetherTheyWereFormallyVerified(t *testing.T) {
	design := func(verdict string, examples int) string {
		return wiringText(t, result.Step{Design: &result.Design{FormalCheck: &result.FormalCheck{Verdict: verdict,
			Counterexamples: make([]result.Counterexample, examples)}}})
	}
	at := domain.Instant(0)
	// WHY: 1試行のトークンは入力の数に、出力の1とキャッシュの2を足した数になる
	end := func(lane string, id domain.StepID, d domain.GateDecision, text string, input int64) domain.Entry {
		at++
		return wiringEnd(t, lane, id, d, at, text).WithUsage(domain.NewUsage(input, 1, 2))
	}
	entries := []domain.Entry{
		end("r1/a", domain.StepDesign, domain.GateAsk, "{}", 10),
		end("r1/a", domain.StepDesign, domain.GateRedo, design("checked", 9), 20),
		end("r1/a", domain.StepDesign, domain.GatePass, design("checked", 2), 30),
		end("r1/a/s1", domain.StepImplement, domain.GateBack, "{}", 1000),
		end("r1/a", domain.StepDesign, domain.GatePass, design("checked", 1), 40),
		end("r1/b", domain.StepDesign, domain.GatePass, design("not_needed", 0), 50),
		end("r1/b/s1", domain.StepImplement, domain.GatePass, "{}", 1000),
		end("r1/c", domain.StepDesign, domain.GatePass, design("skipped", 1), 60),
		end("r1/c/s1", domain.StepImplement, domain.GateBack, "{}", 1000),
		end("r1/c/s2", domain.StepImplement, domain.GateBack, "{}", 1000),
		end("r2/d", domain.StepDesign, domain.GatePass, design("checked", 7), 70),
	}
	ja := "した 2 件（トークン 112・設計へ戻った 1 回）・しなかった 1 件（トークン 53・設計へ戻った 0 回）・飛ばした 1 件（トークン 63・設計へ戻った 2 回）・見つかった反例 4 件"
	en := "verified 2 (tokens 112, returned to design 1), not needed 1 (tokens 53, returned to design 0), skipped 1 (tokens 63, returned to design 2), counterexamples found 4"
	if got := tableCell(FiguresTable(entries, 1, nil), "N11"); got != ja {
		t.Errorf("日本語の N11 %q", got)
	}
	if got := tableCell(FiguresTableIn(entries, 1, nil, message.English), "N11"); got != en {
		t.Errorf("英語の N11 %q", got)
	}
}

func TestFiguresHaveNoFormalVerificationRowWithoutSuchDesigns(t *testing.T) {
	off := wiringText(t, result.Step{Design: &result.Design{}})
	entries := []domain.Entry{wiringEnd(t, "r1/a", domain.StepDesign, domain.GatePass, 1, off)}
	if table := FiguresTable(entries, 1, nil); strings.Contains(table, "N11") {
		t.Errorf("欄の無い設計なのに行が増えた:\n%s", table)
	}
}
