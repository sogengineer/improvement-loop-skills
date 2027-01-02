//declscope:core

package step

import (
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type Request struct {
	verdict    string
	theme      string
	reconsider string
}

func NewRequest(verdict, theme, reconsiderWhen string) Request {
	return Request{verdict: verdict, theme: theme, reconsider: reconsiderWhen}
}

type Facts struct {
	step         domain.StepID
	questions    int
	requests     []Request
	adoptCap     int
	misses       []string
	unusable     int
	slices       []progress.Slice
	schemaChange bool
	commits      int
	files        []string
	merged       bool
	conflicts    int
	defect       bool
	guardRefused []string
	passed       bool
	high         int
	medium       int
	named        int
	met          []string
	unmet        int
	conflict     bool
	state        string
	headMatches  bool
	tree         string
	refused      string
	refusal      message.Text
	moved        bool
	backWhy      string
	metrics      bool
	violation    string
}

func NewIntakeFacts(requests []Request, adoptCap int) Facts {
	return Facts{step: domain.StepIntake, requests: append([]Request(nil), requests...), adoptCap: adoptCap}
}

func NewDesignFacts(misses []string, unusable int, slices []progress.Slice, schemaChange bool) Facts {
	return Facts{step: domain.StepDesign, misses: append([]string(nil), misses...), unusable: unusable,
		slices: append([]progress.Slice(nil), slices...), schemaChange: schemaChange}
}

func NewImplementFacts(commits int, files []string, merged bool, conflicts int, defect bool) Facts {
	return Facts{step: domain.StepImplement, commits: commits, files: append([]string(nil), files...), merged: merged,
		conflicts: conflicts, defect: defect}
}

func NewCheckFacts(passed bool, tree string) Facts {
	return Facts{step: domain.StepCheck, passed: passed, tree: tree}
}

func NewReviewFacts(high, medium int) Facts {
	return Facts{step: domain.StepReview, high: high, medium: medium}
}

func NewAcceptFacts(met []string, unmet int) Facts {
	return Facts{step: domain.StepAccept, met: append([]string(nil), met...), unmet: unmet}
}

func NewPublishFacts(state string, headMatches bool, tree, refused string, conflict bool) Facts {
	return Facts{step: domain.StepPublish, state: state, headMatches: headMatches, tree: tree, refused: refused, refusal: message.Rendered(refused, refused), conflict: conflict}
}

// WHY: 呼ばなければ0。名指しの指摘は high か medium にも数えたうえで渡す
func (f Facts) WithNamed(n int) Facts {
	f.named = n
	return f
}

func (f Facts) WithGuardRefused(reasons []string) Facts {
	f.guardRefused = append([]string(nil), reasons...)
	return f
}

func (f Facts) WithViolation(excerpt string) Facts {
	f.violation = excerpt
	return f
}

func (f Facts) WithMoved(moved bool) Facts {
	f.moved = moved
	return f
}

func (f Facts) WithBack(why string) Facts {
	f.backWhy = why
	return f
}

// WHY: 渡さない呼び手の断りは、両方の言語で同じ字のまま理由に出す
func (f Facts) WithRefusal(why message.Text) Facts {
	f.refusal = why
	return f
}

func NewRetroFacts(metrics bool) Facts {
	return Facts{step: domain.StepRetro, metrics: metrics}
}

func (f Facts) WithQuestions(n int) Facts {
	f.questions = n
	return f
}
