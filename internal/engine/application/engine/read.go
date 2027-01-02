//declscope:core

package engine

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	verdictAdopt = "adopt"
	verdictMet   = "met"
	severityHigh = "high"
	severityMid  = "medium"
	severityLow  = "low"
)

func encodeResult(r *result.Step) (string, error) {
	raw, err := json.Marshal(r)
	if err != nil {
		return "", message.Errorf("結果を記録の字にできない: %w", "Cannot turn the result into the text of a log entry: %w", err)
	}
	return string(raw), nil
}

func Readings(e domain.Entry) progress.Reading {
	r, ok := result.Decode(e.StepResult())
	if !ok {
		return progress.NewTreeReading("")
	}
	switch {
	case slices.ContainsFunc(r.Questions, func(q result.Question) bool { return q.ID == wrap.FormalQuestion || q.ID == wrap.RoomQuestion }):
		return progress.NewNarrowAskReading()
	case r.Intake != nil:
		var themes []progress.Adopted
		for _, req := range r.Intake.Requests {
			if req.Verdict == verdictAdopt && req.Theme != "" {
				themes = append(themes, progress.NewAdopted(req.Theme, req.Source).WithBranch(req.Branch))
			}
		}
		return progress.NewIntakeReading(themes)
	case r.Design != nil:
		criteria := make([]string, 0, len(r.Design.Criteria))
		for _, c := range r.Design.Criteria {
			criteria = append(criteria, c.ID)
		}
		return progress.NewDesignReading(slicesOf(r.Design), criteria)
	case r.Implement != nil:
		return progress.NewImplementReading(len(r.Implement.Commits))
	case r.Check != nil:
		return progress.NewTreeReading(r.Check.Tree)
	case r.Publish != nil:
		return progress.NewPublishReading(r.Publish.Tree, r.Publish.MainHead, r.Publish.State)
	}
	return progress.NewTreeReading("")
}

func replyFacts(run domain.Run, r *result.Step, adoptCap int, p progress.Progress) step.Facts {
	f := factsOf(run.Step(), r, adoptCap).WithQuestions(len(r.Questions))
	if run.Step() == domain.StepPublish && r.Publish != nil {
		f = f.WithMoved(moved(run, r.Publish, p))
	}
	return f
}

func moved(run domain.Run, pub *result.Publish, p progress.Progress) bool {
	t, ok := p.LatestTheme(run.Target().Theme())
	if !ok || pub.Refused != "" || pub.Tree == "" {
		return false
	}
	checked := t.CheckedTree()
	if progress.IsMainID(run.Target().Slice()) {
		checked = t.MergeOf(run.Target().Slice()).CheckedTree()
	}
	return checked != "" && pub.Tree != checked
}

func factsOf(id domain.StepID, r *result.Step, adoptCap int) step.Facts {
	switch {
	case id == domain.StepIntake && r.Intake != nil:
		reqs := make([]step.Request, 0, len(r.Intake.Requests))
		for _, q := range r.Intake.Requests {
			reqs = append(reqs, step.NewRequest(q.Verdict, q.Theme, q.ReconsiderWhen))
		}
		return step.NewIntakeFacts(reqs, adoptCap)
	case id == domain.StepDesign && r.Design != nil:
		return designFacts(r.Design)
	case id == domain.StepImplement && r.Implement != nil:
		i := r.Implement
		return step.NewImplementFacts(len(i.Commits), i.Files, i.Merged, len(i.Conflicts), i.Defect != "").WithGuardRefused(i.GuardRefused).WithViolation(violationOf(i.Rules))
	case id == domain.StepCheck && r.Check != nil:
		return step.NewCheckFacts(r.Check.Passed, r.Check.Tree)
	case id == domain.StepReview && r.Review != nil:
		return reviewFacts(r.Review)
	case id == domain.StepAccept && r.Accept != nil:
		return acceptFacts(r.Accept)
	case id == domain.StepPublish && r.Publish != nil:
		return publishFacts(r.Publish)
	case id == domain.StepRetro && r.Retro != nil:
		return step.NewRetroFacts(r.Retro.Metrics != "")
	}
	return emptyFacts(id)
}

func violationOf(r *result.Rules) string {
	if r == nil {
		return ""
	}
	return r.Violation
}

// WHY: 問いも欄も無い返答が通らないよう、空の事実は通過判定に落ちる値にする
func emptyFacts(id domain.StepID) step.Facts {
	switch id {
	case domain.StepIntake:
		return step.NewIntakeFacts(nil, 0)
	case domain.StepDesign:
		return step.NewDesignFacts(nil, 0, nil, false)
	case domain.StepImplement:
		return step.NewImplementFacts(0, nil, false, 0, false)
	case domain.StepCheck:
		return step.NewCheckFacts(false, "")
	case domain.StepReview:
		return step.NewReviewFacts(1, 0)
	case domain.StepAccept:
		return step.NewAcceptFacts(nil, 1)
	case domain.StepPublish:
		return noPullFacts()
	}
	return step.NewRetroFacts(false)
}

func noPullFacts() step.Facts {
	why := message.New("結果に PR の欄が無い", "The result has no PR field")
	return step.NewPublishFacts("", false, "", why.In(message.Japanese), false).WithRefusal(why)
}

func designFacts(d *result.Design) step.Facts {
	var misses []string
	for _, p := range d.Premises {
		if p.Miss != "" {
			misses = append(misses, p.Miss)
		}
	}
	unusable := 0
	for _, c := range d.Criteria {
		// WHY: 追加の指定の id と重なると、1つの証拠で、確かめていない指定まで済みになる
		if strings.TrimSpace(c.Verify) == "" || strings.HasPrefix(c.ID, progress.SteerPrefix) {
			unusable++
		}
	}
	return step.NewDesignFacts(misses, unusable, slicesOf(d), d.SchemaChange)
}

func slicesOf(d *result.Design) []progress.Slice {
	slices := make([]progress.Slice, 0, len(d.Slices))
	for _, s := range d.Slices {
		slices = append(slices, progress.NewSlice(s.ID, s.Needs, s.Files))
	}
	return slices
}

func reviewFacts(r *result.Review) step.Facts {
	high, medium, named := 0, 0, 0
	for _, f := range r.Findings {
		if f.Names() {
			named++
		}
		switch f.Weight() {
		case severityHigh:
			high++
		case severityMid:
			medium++
		}
	}
	return step.NewReviewFacts(high, medium).WithNamed(named)
}

// WHY: 証拠の無い「満たす」を数えると、確かめていない条件で受け入れが通る
func acceptFacts(a *result.Accept) step.Facts {
	var met []string
	unmet := 0
	for _, c := range a.Criteria {
		if c.Verdict == verdictMet && strings.TrimSpace(c.Evidence) != "" {
			met = append(met, c.ID)
			continue
		}
		unmet++
	}
	return step.NewAcceptFacts(met, unmet)
}

// WHY: 出し口は手元の先頭を押し上げてから PR を返すので、先頭が読めれば PR の先頭とみなす
func publishFacts(p *result.Publish) step.Facts {
	conflict := strings.HasPrefix(p.Refused, wrap.ConflictRefusal)
	back := ""
	switch {
	case strings.HasPrefix(p.Refused, wrap.PrePublishRefusal):
		back = step.WhyPrePublish
	case strings.HasPrefix(p.Refused, wrap.CIRefusal):
		back = step.WhyCI
	}
	refused := p.Refused
	if conflict || back != "" {
		refused = ""
	}
	return step.NewPublishFacts(p.State, p.Head != "", p.Tree, refused, conflict).WithBack(back).WithRefusal(wrap.RefusalText(refused))
}

// WHY: 包みがスライスをテーマへ取り込む前に、通過判定と同じ畳みで宣言を引く（取り込みと判定で宣言の読み方を分けない）
func Declared(entries []domain.Entry, round int, theme, slice string) []string {
	t, _ := progress.FoldWith(entries, Readings).Theme(round, theme)
	files, _ := t.SliceFiles(slice)
	return files
}

func Defects(entries []domain.Entry, round int, theme string) int {
	t, _ := progress.FoldWith(entries, Readings).Theme(round, theme)
	return t.Defects()
}
