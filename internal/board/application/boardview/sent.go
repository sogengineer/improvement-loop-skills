//declscope:core

package boardview

import (
	"slices"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/wording"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type sending struct {
	g       groups
	files   []string
	commits []string
	count   int
	replied bool
}

func (r relay) send(i int, id domain.StepID) ([]Group, *int, []string) {
	out := &sending{g: groups{language: r.s.snap.Language}}
	for _, u := range r.last(i) {
		res, ok := result.Decode(u.ended.StepResult())
		if !ok || u.ended.Reason() != domain.ReplyRecorded {
			continue
		}
		out.replied = out.replied || !u.ended.NotStarted()
		r.sendOne(out, u, res)
		for _, q := range res.Questions {
			out.g.add("question", nil, q.Title)
		}
	}
	if id == domain.StepImplement && out.replied {
		slices.Sort(out.files)
		out.g.count("changes", nil, len(slices.Compact(out.files)))
		out.count = len(out.commits)
	}
	if !out.replied || id == domain.StepPublish {
		return out.g.list(), nil, r.titles(out.commits)
	}
	return out.g.list(), &out.count, r.titles(out.commits)
}

func (r relay) titles(hashes []string) []string {
	out := []string{}
	if r.subjects == nil || len(hashes) == 0 {
		return out
	}
	found := r.subjects(hashes)
	for _, hash := range hashes {
		if found[hash] != "" {
			out = append(out, wording.Clean(found[hash], r.s.snap.Language))
		}
	}
	return out
}

func (r relay) sendOne(out *sending, u pathRun, res *result.Step) {
	switch {
	case res.Design != nil:
		out.design(res.Design)
	case res.Implement != nil:
		r.sendImplement(out, res.Implement, r.before(u))
	case res.Check != nil:
		out.check(res.Check, r.checks[pathKey(u.ended)])
	case res.Review != nil:
		out.review(res.Review)
	case res.Accept != nil:
		out.accept(res.Accept, r.judged(r.before(u)))
	case res.Publish != nil:
		out.publish(res.Publish, u.ended)
	}
}

func (s *sending) design(d *result.Design) {
	s.count += len(d.Premises)
	s.g.add("criteria", nil, criteriaTexts(d)...)
	for _, p := range d.Premises {
		s.g.add("premises", nil, p.Claim)
	}
	for _, slice := range d.Slices {
		s.g.add("slices", nil, slice.Title)
	}
}

func (r relay) sendImplement(out *sending, res *result.Implement, before []domain.Entry) {
	out.g.at("changes", nil)
	out.files = append(out.files, res.Files...)
	for _, c := range res.Commits {
		if !slices.Contains(out.commits, c) {
			out.commits = append(out.commits, c)
		}
	}
	for _, reply := range res.Replies {
		if kind := reply.Action; kind == "fixed" || kind == "rebutted" {
			out.g.add(kind, nil, r.findingText(before, reply))
		}
	}
	out.g.add("notes", nil, res.Handoff.Notes)
}

func (s *sending) check(c *result.Check, ran int) {
	s.count += ran
	if c.Passed {
		s.g.count("checks", nil, ran)
		return
	}
	lines, more := failLines(c.Failures)
	s.g.add("failures", nil, lines...)
	s.g.cut("failures", more)
}

func (s *sending) review(v *result.Review) {
	s.count += len(v.Findings)
	for _, f := range v.Findings {
		kind := "minor"
		switch f.Severity {
		case severityHigh:
			kind = "severe"
		case severityMedium:
			kind = "findings"
		}
		s.g.add(kind, nil, f.Text)
	}
	if len(v.Findings) == 0 {
		s.g.count("clean", nil, 0)
	}
}

func (s *sending) accept(a *result.Accept, design *result.Design) {
	s.count += len(a.Criteria)
	met, unmet := verdicts(a, design)
	for _, id := range met {
		s.g.put("met", nil, criterionText(design, id, s.g.language))
	}
	for _, id := range unmet {
		s.g.put("unmet", nil, criterionText(design, id, s.g.language))
	}
	if a.PullBodyText != "" {
		s.g.pullBody(nil, a.PullBodyText)
	}
}

// WHY: 受け入れを戻す決まりと同じ数え方。別に数えると、全部満たしたのに戻ったように見える
func verdicts(a *result.Accept, design *result.Design) (met, unmet []string) {
	for _, c := range a.Criteria {
		if c.Verdict == verdictMet && strings.TrimSpace(c.Evidence) != "" {
			met = append(met, c.ID)
			continue
		}
		unmet = append(unmet, c.ID)
	}
	for _, c := range design.Criteria {
		if !slices.Contains(met, c.ID) && !slices.Contains(unmet, c.ID) {
			unmet = append(unmet, c.ID)
		}
	}
	return met, unmet
}

func (s *sending) publish(p *result.Publish, ended domain.Entry) {
	if p.Refused == "" && ended.Decision() == domain.GatePass {
		s.g.count("pull", nil, 1)
		return
	}
	why := p.Refused
	if why == "" {
		why = ended.Note()
	}
	lines, more := failLines(why)
	s.g.add("refused", nil, refusedLines(lines, why, s.g.language)...)
	s.g.cut("refused", more)
}

// WHY: 返事は指摘の記号だけを持つので、指摘の文を引く。記号は後のレビューが別の文に使い回す
func (r relay) findingText(before []domain.Entry, reply result.FindingReply) string {
	text := reply.Evidence
	for _, e := range before {
		if res, ok := result.Decode(e.StepResult()); ok && res.Review != nil && e.Lane() == r.t.lane {
			for _, f := range res.Review.Findings {
				if f.ID == reply.Finding {
					text = f.Text
				}
			}
		}
	}
	return text
}

func criteriaTexts(d *result.Design) []string {
	out := make([]string, 0, len(d.Criteria))
	for _, c := range d.Criteria {
		out = append(out, c.Text)
	}
	return out
}

func criterionText(d *result.Design, id string, l message.Language) string {
	if n := slices.IndexFunc(d.Criteria, func(c result.Criterion) bool { return c.ID == id }); n >= 0 {
		return d.Criteria[n].Text
	}
	// WHY: 設計に無い条件の判定でも受け入れは戻る。空で返すと、戻した理由が並ばない
	return message.New("設計に無い条件（%s）", "Criterion not in the design (%s)", id).In(l)
}

func bullets(body string) []string {
	found := pullBullet.FindAllStringSubmatch(body, pullBulletMax)
	out := make([]string, 0, len(found))
	for _, m := range found {
		out = append(out, m[1])
	}
	return out
}

type groups struct {
	all      []Group
	language message.Language
}

func (g *groups) at(kind string, from *From) *Group {
	n := slices.IndexFunc(g.all, func(o Group) bool { return o.Kind == kind })
	if n < 0 {
		g.all, n = append(g.all, Group{Kind: kind, From: from, Items: []string{}}), len(g.all)
	}
	return &g.all[n]
}

func (g *groups) add(kind string, from *From, texts ...string) {
	for _, text := range texts {
		if strings.TrimSpace(text) != "" {
			g.put(kind, from, wording.Clean(text, g.language))
		}
	}
}

// WHY: 組み立てた行は部分ごとに字を整えてあり、まとめて整えると矢印の前後が消えうる
func (g *groups) put(kind string, from *From, item string) {
	if o := g.at(kind, from); !slices.Contains(o.Items, item) {
		o.Items = append(o.Items, item)
		o.Count = len(o.Items)
	}
}

// WHY: 箇条の無い本文もある。組ごと落とすと、本文を渡していないように見える
func (g *groups) pullBody(from *From, body string) {
	g.at("pull_body", from)
	g.add("pull_body", from, bullets(body)...)
}

func (g *groups) count(kind string, from *From, n int) { g.at(kind, from).Count = n }

func (g *groups) cut(kind string, more int) {
	if more > 0 {
		g.at(kind, nil).More += more
	}
}

func (g *groups) list() []Group { return append([]Group{}, g.all...) }
