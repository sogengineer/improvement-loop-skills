//go:build unix

//declscope:namespace standin

package scenario

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/stepfile"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type standinTicket struct {
	lane   string
	run    domain.Run
	model  string
	seat   string
	branch string
}

//declscope:shared
const standinMainLane = "main-1"

func standinNext(entries []domain.Entry, now domain.Instant, mainHead string) (standinTicket, bool) {
	f := standinFoldOf(entries)
	if f.halted || f.loopEscalated {
		return standinTicket{}, false
	}
	for _, l := range f.lanes {
		if l.open {
			return standinTicket{}, false
		}
	}
	round := f.lane("r1")
	if !round.passed[domain.StepIntake] {
		return standinIssue(round, domain.StepIntake, "", "", now)
	}
	theme := standinTheme(round)
	if theme == "" {
		return standinIssue(round, domain.StepRetro, "", "", now)
	}
	lane := f.lane("r1/" + theme)
	if !lane.closed && !lane.escalated {
		return standinThemeStep(&f, lane, theme, now)
	}
	if merge := f.lane(lane.name + "/" + standinMainLane); lane.closed && !merge.passed[domain.StepPublish] && standinMoved(lane, mainHead) {
		return standinIssue(merge, domain.StepPublish, theme, standinMainLane, now)
	}
	return standinIssue(round, domain.StepRetro, "", "", now)
}

func standinIssue(l *standinLane, id domain.StepID, theme, slice string, now domain.Instant) (standinTicket, bool) {
	if l.closed || l.escalated || l.asked || l.wakeAt > now {
		return standinTicket{}, false
	}
	t := standinTicket{lane: l.name, run: domain.NewRun(id, domain.NewTarget(theme, slice), l.attempts+1), model: "fake-model", seat: "main"}
	if id == domain.StepReview {
		t.model, t.seat = "fake-codex", "independent"
	}
	if theme != "" {
		t.branch = "feature/" + theme
	}
	return t, true
}

func standinTheme(round *standinLane) string {
	for _, e := range round.ends {
		var r result.Step
		if e.Decision() != domain.GatePass || json.Unmarshal([]byte(e.StepResult()), &r) != nil || r.Intake == nil {
			continue
		}
		for _, req := range r.Intake.Requests {
			if req.Verdict == "adopt" {
				return req.Theme
			}
		}
	}
	return ""
}

func standinThemeStep(f *standinFold, lane *standinLane, theme string, now domain.Instant) (standinTicket, bool) {
	order := []domain.StepID{domain.StepDesign, domain.StepImplement, domain.StepCheck, domain.StepReview, domain.StepAccept, domain.StepPublish}
	next := domain.StepDesign
	if end := lane.lastEnd; end != nil {
		next = end.Run().Step()
		switch end.Decision() {
		case domain.GateBack:
			next = domain.StepImplement
		case domain.GatePass:
			if next == domain.StepDesign {
				return standinSlices(f, lane, theme, now)
			}
			for i, id := range order[:len(order)-1] {
				if id == next {
					next = order[i+1]
					break
				}
			}
		}
	}
	return standinIssue(lane, next, theme, "", now)
}

func standinSlices(f *standinFold, lane *standinLane, theme string, now domain.Instant) (standinTicket, bool) {
	var r result.Step
	if json.Unmarshal([]byte(lane.lastEnd.StepResult()), &r) != nil || r.Design == nil {
		return standinTicket{}, false
	}
	for _, s := range r.Design.Slices {
		sl := f.lane(lane.name + "/" + s.ID)
		if !sl.closed {
			return standinIssue(sl, domain.StepImplement, theme, s.ID, now)
		}
	}
	return standinIssue(lane, domain.StepCheck, theme, "", now)
}

func standinMoved(lane *standinLane, mainHead string) bool {
	for _, e := range lane.ends {
		var r result.Step
		if e.Decision() == domain.GatePass && json.Unmarshal([]byte(e.StepResult()), &r) == nil && r.Publish != nil {
			return mainHead != "" && r.Publish.MainHead != mainHead
		}
	}
	return false
}

func standinRecord(issued domain.Entry, o stepfile.Outcome, now domain.Instant) ([]domain.Entry, error) {
	stamp := domain.NewStamp(now, issued.Round(), issued.Lane(), issued.Token())
	run := issued.Run()
	out := make([]domain.Entry, 0, len(o.Checks)+1)
	for _, c := range o.Checks {
		out = append(out, domain.NewCheckRanEntry(stamp, c.Check, c.Tree, c.Passed, domain.Span(c.TookMS), c.FullRunReason))
	}
	var end domain.Entry
	switch domain.Reason(o.Reason) {
	case domain.ReplyRecorded:
		decision, closes := standinJudge(issued, o.StepResult)
		raw, err := json.Marshal(o.StepResult)
		if err != nil {
			return nil, fmt.Errorf("結果を作れない: %w", err)
		}
		if end, err = domain.NewJudgedEntry(stamp, run, decision, closes, string(raw)); err != nil {
			return nil, fmt.Errorf("実行の終わりを作れない: %w", err)
		}
	case domain.UsageLimit, domain.ProviderDown:
		end = domain.NewDeferredEntry(stamp, run, domain.Reason(o.Reason), now+domain.Instant(standinWakeMS))
	case domain.ReplyRefused:
		end = domain.NewReapedEntry(stamp, run, domain.ReplyRefused, false).WithNote(strings.Join(o.Refusal, "\n"))
	case domain.PermissionDenied:
		end = domain.NewReapedEntry(stamp, run, domain.PermissionDenied, false).WithNote(strings.Join(o.Denied, "\n"))
	default:
		end = domain.NewReapedEntry(stamp, run, domain.NoReply, false)
	}
	usage := domain.NewMissingUsage(o.UsageMissing)
	if o.Usage != nil {
		usage = domain.NewUsage(o.Usage.Input, o.Usage.Output, o.Usage.Cache)
	}
	return append(out, end.WithUsage(usage).WithSeat(issued.Model(), issued.Seat())), nil
}

const standinWakeMS = 500

func standinJudge(issued domain.Entry, r *result.Step) (domain.GateDecision, bool) {
	if r == nil {
		return domain.GateRedo, false
	}
	if len(r.Questions) > 0 {
		return domain.GateAsk, false
	}
	slice := issued.Run().Target().Slice()
	switch issued.Run().Step() {
	case domain.StepDesign:
		for _, p := range r.Design.Premises {
			if p.Miss == "purpose" {
				return domain.GateAbandon, true
			}
		}
	case domain.StepImplement:
		return domain.GatePass, slice != ""
	case domain.StepCheck:
		if !r.Check.Passed {
			return domain.GateBack, false
		}
	case domain.StepReview:
		for _, finding := range r.Review.Findings {
			if finding.Severity != "low" {
				return domain.GateBack, false
			}
		}
	case domain.StepAccept:
		for _, c := range r.Accept.Criteria {
			if c.Verdict != "met" {
				return domain.GateBack, false
			}
		}
	case domain.StepPublish:
		return standinJudgePublish(r.Publish)
	case domain.StepRetro:
		return domain.GatePass, true
	}
	return domain.GatePass, false
}

func standinJudgePublish(p *result.Publish) (domain.GateDecision, bool) {
	if p == nil || p.Number == 0 || p.Refused != "" {
		return domain.GateRedo, false
	}
	return domain.GatePass, true
}
