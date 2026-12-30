//declscope:namespace templates

package templates

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/reply"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

var destinationsNotCarried = map[string]string{
	"intake.requests[].source":          "値が選択肢で字を入れられない（依頼文の「出どころ」に出る）",
	"review.findings[].severity":        "値が選択肢で字を入れられない（直しの仕事と残した指摘の行に出る）",
	"accept.criteria[].verdict":         "値が選択肢で字を入れられない（受け入れの後の直しの仕事に出る）",
	"implement.replies[].finding":       "指摘の id。残した指摘の行は場所と本文で出る",
	"intake.requests[].score":           "採る順は要求の採否のエージェントが決め、後のステップは使わない",
	"intake.requests[].verdict":         "採った要求だけを渡すので、値は渡さない",
	"intake.requests[].branch":          "PR のブランチ名になる",
	"intake.requests[].reconsider_when": "見送りの引き継ぎは次の版で扱う",
	"intake.requests[].remediates":      "数字の表を数える",
	"design.premises[].claim":           "前提の根拠の扱いは次の版で扱う",
	"design.premises[].miss":            "通過判定が読む",
	"design.schema_change":              "通過判定が読み、人に問う",
	"implement.replies[].action":        "退けた物は指摘の一覧に理由つきで出る",
	"implement.replies[].guard.file":    "エンジンが試験を回す",
	"implement.replies[].guard.name":    "エンジンが試験を回す",
	"implement.replies[].lint.rule":     "エンジンが lint を回す",
	"implement.replies[].lint.files[]":  "エンジンが lint を回す",
	"accept.pull_body":                  "場所のファイルを読み、本文そのものが PR になる",
	"retro.review":                      "振り返りの文書の場所",
	"questions[].id":                    "答えを結ぶ",
	"questions[].kind":                  "問いの確かめが読む",
	"questions[].premise":               "画面の問いのカードに出る",
	"questions[].choices[].id":          "答えを結ぶ",
	"questions[].recommended":           "画面の問いのカードに出る",
	"questions[].why":                   "画面の問いのカードに出る",
}

var destinationsSketchLine = regexp.MustCompile(`^"(\w+)"\??: (.*?),?$`)

func destinationsMarker(path string) string { return "‹" + path + "›" }

func destinationsMarkedReply(t *testing.T, id domain.StepID) (map[string]any, []string) {
	text, ok := reply.Sketch(id)
	if !ok {
		t.Fatalf("%s の形が無い", id)
	}
	type frame struct {
		object map[string]any
		path   string
	}
	root := map[string]any{}
	stack := []frame{{root, ""}}
	var paths []string
	for _, line := range strings.Split(text, "\n")[1:] {
		line = strings.TrimSpace(line)
		m := destinationsSketchLine.FindStringSubmatch(line)
		if m == nil {
			if strings.HasPrefix(line, "}") && len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
			continue
		}
		key, value, top := m[1], m[2], stack[len(stack)-1]
		path := strings.TrimPrefix(top.path+"."+key, ".")
		child := map[string]any{}
		switch {
		case value == "{":
			top.object[key] = child
			stack = append(stack, frame{child, path})
			continue
		case value == "[ {":
			top.object[key] = []any{child}
			stack = append(stack, frame{child, path + "[]"})
			continue
		case strings.HasPrefix(value, "[ "):
			path += "[]"
			top.object[key] = []any{destinationsMarker(path)}
		case strings.HasPrefix(value, "文字列"):
			top.object[key] = destinationsMarker(path)
		case strings.HasPrefix(value, `"`):
			top.object[key] = strings.Split(value, `"`)[1]
		case value == "整数":
			top.object[key] = 7
		default:
			top.object[key] = true
		}
		paths = append(paths, path)
	}
	return root, paths
}

// WHY: 全部の依頼文をまとめて探すと、受け入れに渡らない低い指摘と退けた指摘に気づけない
func TestTheAcceptBriefCarriesTheLowAndRebuttedFindings(t *testing.T) {
	finding := func(id, severity string) result.Finding {
		return result.Finding{ID: id, Severity: severity, Location: destinationsMarker(id + "-location"), Text: destinationsMarker(id + "-text")}
	}
	row := func(id domain.StepID, gate domain.GateDecision, step result.Step) domain.Entry {
		raw, err := json.Marshal(step)
		if err != nil {
			t.Fatal(err)
		}
		e, err := domain.NewJudgedEntry(domain.NewStamp(1, 1, "r1/t", 1), domain.NewRun(id, domain.NewTarget("t", ""), 1), gate, false, string(raw))
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	entries := []domain.Entry{
		row(domain.StepReview, domain.GateBack, result.Step{Review: &result.Review{Findings: []result.Finding{finding("no", "high")}}}),
		row(domain.StepImplement, domain.GatePass, result.Step{Implement: &result.Implement{Replies: []result.FindingReply{{Finding: "no", Action: "rebutted", Evidence: destinationsMarker("evidence")}}}}),
		row(domain.StepReview, domain.GatePass, result.Step{Review: &result.Review{Findings: []result.Finding{finding("low", "low")}}}),
	}
	got, err := engine.NewBriefs(New(), "").Render(domain.StepAccept, wrap.BriefInputs{Order: shape.Order{Loop: "/loop", Round: 1, Theme: "t", Lane: "r1/t", Step: domain.StepAccept, Attempt: 1}, Entries: entries})
	if err != nil {
		t.Fatal(err)
	}
	for _, mark := range []string{"low-location", "low-text", "no-location", "no-text", "evidence"} {
		if !strings.Contains(got, destinationsMarker(mark)) {
			t.Errorf("受け入れの依頼文に %s が無い: %q", mark, got)
		}
	}
}

func TestEveryReplyFieldReachesALaterBriefOrThePullBody(t *testing.T) {
	replies := map[domain.StepID]map[string]any{}
	all := map[string]bool{}
	for _, id := range domain.StepIDs() {
		root, paths := destinationsMarkedReply(t, id)
		replies[id] = root
		for _, p := range paths {
			all[p] = true
		}
	}
	theme, slice := destinationsMarker("intake.requests[].theme"), destinationsMarker("design.slices[].id")
	themeLane, sliceLane := "r1/"+theme, "r1/"+theme+"/"+slice
	row := func(id domain.StepID, lane string, gate domain.GateDecision, edit func(body map[string]any)) domain.Entry {
		raw, err := json.Marshal(replies[id])
		if err != nil {
			t.Fatal(err)
		}
		if edit != nil {
			var copied map[string]any
			if err := json.Unmarshal(raw, &copied); err != nil {
				t.Fatal(err)
			}
			edit(copied[string(id)].(map[string]any))
			if raw, err = json.Marshal(copied); err != nil {
				t.Fatal(err)
			}
		}
		e, err := domain.NewJudgedEntry(domain.NewStamp(1, 1, lane, 1), domain.NewRun(id, domain.NewTarget(theme, ""), 1), gate, false, string(raw))
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	first := func(body map[string]any, key string) map[string]any { return body[key].([]any)[0].(map[string]any) }
	intake := row(domain.StepIntake, "r1", domain.GatePass, nil)
	design := row(domain.StepDesign, themeLane, domain.GatePass, nil)
	implement := row(domain.StepImplement, themeLane, domain.GatePass, nil)
	rebutted := row(domain.StepImplement, themeLane, domain.GatePass, func(b map[string]any) {
		first(b, "replies")["action"], first(b, "replies")["finding"] = "rebutted", destinationsMarker("review.findings[].id")
	})
	review := func(gate domain.GateDecision) domain.Entry { return row(domain.StepReview, themeLane, gate, nil) }
	unmet := row(domain.StepAccept, themeLane, domain.GateBack, func(b map[string]any) { first(b, "criteria")["verdict"] = "unmet" })
	asked := row(domain.StepImplement, themeLane, domain.GateAsk, nil)
	answer := domain.NewAnsweredEntry(domain.NewStamp(2, 1, themeLane, 0),
		`{"question":"`+destinationsMarker("questions[].id")+`","choice":"`+destinationsMarker("questions[].choices[].id")+`"}`)

	var seen []string
	render := func(id domain.StepID, round int, sliceID string, entries ...domain.Entry) {
		lane := themeLane
		if sliceID != "" {
			lane = sliceLane
		}
		o := shape.Order{Loop: "/loop", Round: round, Theme: theme, Slice: sliceID, Lane: lane, Step: id, Attempt: 1}
		text, err := engine.NewBriefs(New(), "").Render(id, wrap.BriefInputs{Order: o, Entries: entries})
		if err != nil {
			t.Fatal(err)
		}
		seen = append(seen, text)
	}
	render(domain.StepDesign, 1, "", intake)
	render(domain.StepDesign, 1, "", intake, design, row(domain.StepImplement, sliceLane, domain.GateBack, nil))
	render(domain.StepImplement, 1, slice, intake, design)
	render(domain.StepImplement, 1, "", intake, design, implement)
	render(domain.StepImplement, 1, "", intake, design, review(domain.GateBack))
	render(domain.StepImplement, 1, "", intake, design, unmet)
	render(domain.StepAccept, 1, "", intake, design, review(domain.GateBack), rebutted, review(domain.GatePass))
	render(domain.StepReview, 1, "", intake, design, asked, answer)
	render(domain.StepIntake, 2, "", row(domain.StepRetro, "r1", domain.GatePass, nil))
	render(domain.StepPublish, 1, "", intake)

	text := strings.Join(seen, "")
	paths := make([]string, 0, len(all))
	for path := range all {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		_, listed := destinationsNotCarried[path]
		switch carried := strings.Contains(text, destinationsMarker(path)); {
		case !carried && !listed:
			t.Errorf("返答の欄 %s が、後の依頼文にも PR の本文にも出ない。出すか、destinationsNotCarried に理由つきで足す", path)
		case carried && listed:
			t.Errorf("返答の欄 %s は出ているので、destinationsNotCarried から外す", path)
		}
	}
	for path := range destinationsNotCarried {
		if !all[path] {
			t.Errorf("destinationsNotCarried の %s は返答の形に無い", path)
		}
	}
}
