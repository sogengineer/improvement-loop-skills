package reply

import (
	"encoding/json"
	"maps"
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type shapeFormalFields = map[string]any

func shapeFormalWhole() shapeFormalFields {
	return shapeFormalFields{
		"verdict": "checked", "reason": "ロックを扱うので表の順番の行に当たる", "target": "ロックの取り合い", "method": "tla", "range": "書き手は2つまで",
		"properties":      []any{shapeFormalFields{"text": "書き手は同時に1つ", "criterion": "c1", "test": "lock/a_test.go"}},
		"counterexamples": []any{shapeFormalFields{"order": "取る前に切れて、2つが取る", "state": "fixed", "criterion": "c1", "test": "lock/a_test.go"}},
		"not_checked":     []any{"時計のずれ"},
	}
}

func shapeFormalReply(check any, extra string) string {
	body := shapeFormalFields{
		"document": "/loop/design.md", "premises": []any{},
		"criteria": []any{shapeFormalFields{"id": "c1", "text": "t", "verify": "v"}, shapeFormalFields{"id": "c2", "text": "t", "verify": "v"}},
		"slices": []any{
			shapeFormalFields{"id": "s1", "title": "t", "files": []any{"lock/"}, "criteria": []any{"c1"}},
			shapeFormalFields{"id": "s2", "title": "t", "files": []any{"other/b_test.go"}, "criteria": []any{"c2"}},
		},
	}
	if check != nil {
		body["formal_check"] = check
	}
	raw, err := json.Marshal(body)
	if err != nil {
		panic(err)
	}
	return fenced(`{"design":` + string(raw) + extra + `}`)
}

const shapeFormalQuestion = `,"questions":[{"id":"formal-check-left","kind":"decision","title":"穴を残しますか","premise":"2つが取る","choices":[` +
	`{"id":"proceed","label":"残して進める","effect":"穴が残ります"},{"id":"stop","label":"やめる","effect":"テーマを止めます"}],"recommended":"stop","why":"穴が残るためです"}]`

func shapeFormalSaid(t *testing.T, reply string) string {
	t.Helper()
	_, problems := CheckFormalAt("/loop/design.md", "", message.Japanese)(domain.StepDesign, reply)
	return strings.Join(problems, "\n")
}

func shapeFormalEdited(key string, value any) shapeFormalFields {
	check := maps.Clone(shapeFormalWhole())
	if value == nil {
		delete(check, key)
	} else {
		check[key] = value
	}
	return check
}

func TestTheAutoDesignReplyNeedsTheVerdictReasonAndTarget(t *testing.T) {
	step, problems := CheckFormalAt("/loop/design.md", "", message.Japanese)(domain.StepDesign, shapeFormalReply(shapeFormalWhole(), ""))
	if len(problems) != 0 || step.Design.FormalCheck == nil || step.Design.FormalCheck.Counterexamples[0].State != "fixed" {
		t.Fatalf("そろった返答が通らないか、結果に残らない: %q", problems)
	}
	for name, check := range map[string]any{
		"要らない": shapeFormalFields{"verdict": "not_needed", "reason": "文言だけ"},
		"飛ばした": shapeFormalFields{"verdict": "skipped", "reason": "順番を扱う", "target": "ロック", "skip": "no_docker"},
	} {
		if said := shapeFormalSaid(t, shapeFormalReply(check, "")); said != "" {
			t.Errorf("%s の返答が通らない: %s", name, said)
		}
	}
	for want, check := range map[string]any{
		"design.formal_check が無い":      nil,
		"formal_check.verdict が無い":     shapeFormalEdited("verdict", nil),
		"formal_check.reason が無い":      shapeFormalEdited("reason", nil),
		"formal_check.target が要る":      shapeFormalEdited("target", nil),
		"formal_check.method が要る":      shapeFormalEdited("method", nil),
		"formal_check.range が要る":       shapeFormalEdited("range", nil),
		"formal_check.properties が要る":  shapeFormalEdited("properties", []any{}),
		"formal_check.not_checked が要る": shapeFormalEdited("not_checked", nil),
		"formal_check.skip が要る":        shapeFormalFields{"verdict": "skipped", "reason": "r", "target": "t"},
	} {
		if said := shapeFormalSaid(t, shapeFormalReply(check, "")); !strings.Contains(said, want) {
			t.Errorf("%q と断らない: %s", want, said)
		}
	}
}

func TestAnOpenCounterexampleNeedsAQuestion(t *testing.T) {
	open := shapeFormalEdited("counterexamples", []any{shapeFormalFields{"order": "2つが取る", "state": "open", "criterion": "c1", "test": "lock/a_test.go"}})
	if said := shapeFormalSaid(t, shapeFormalReply(open, "")); !strings.Contains(said, "questions が無い") {
		t.Errorf("残った反例があるのに問いの無い返答が通る: %s", said)
	}
	if said := shapeFormalSaid(t, shapeFormalReply(open, shapeFormalQuestion)); said != "" {
		t.Errorf("問いのある返答が通らない: %s", said)
	}
}

func TestAnUnrelatedQuestionDoesNotCoverAnOpenCounterexample(t *testing.T) {
	open := shapeFormalEdited("counterexamples", []any{shapeFormalFields{"order": "2つが取る", "state": "open", "criterion": "c1", "test": "lock/a_test.go"}})
	for name, question := range map[string]string{
		"別の id":       strings.Replace(shapeFormalQuestion, "formal-check-left", "other-question", 1),
		"順番が書いていない":   strings.Replace(shapeFormalQuestion, `"premise":"2つが取る"`, `"premise":"2つが取る順番が残ります"`, 1),
		"proceed が無い": strings.Replace(shapeFormalQuestion, `"id":"proceed"`, `"id":"go-on"`, 1),
	} {
		if said := shapeFormalSaid(t, shapeFormalReply(open, question)); !strings.Contains(said, "order と同じ字だけにする") {
			t.Errorf("%s の問いで通る: %s", name, said)
		}
	}
}

func TestATestPathThatClimbsOutOfTheSliceIsRefused(t *testing.T) {
	row := shapeFormalFields{"text": "x", "criterion": "c1", "test": "lock/../other/b_test.go"}
	if said := shapeFormalSaid(t, shapeFormalReply(shapeFormalEdited("properties", []any{row}), "")); !strings.Contains(said, "スライスの files に無い") {
		t.Errorf("スライスの外を指す試験が通る: %s", said)
	}
}

func TestEveryCheckedOrderNeedsACriterionAndATestInTheSlice(t *testing.T) {
	for _, list := range []string{"properties", "counterexamples"} {
		for want, c := range map[string]struct{ criterion, test string }{
			"design.criteria に無い": {"c9", "lock/a_test.go"},
			"スライスの files に無い":     {"c1", "other/b_test.go"},
		} {
			row := shapeFormalFields{"text": "x", "criterion": c.criterion, "test": c.test}
			if list == "counterexamples" {
				row = shapeFormalFields{"order": "x", "state": "fixed", "criterion": c.criterion, "test": c.test}
			}
			if said := shapeFormalSaid(t, shapeFormalReply(shapeFormalEdited(list, []any{row}), "")); !strings.Contains(said, want) {
				t.Errorf("%s の %q を断らない: %s", list, want, said)
			}
		}
	}
}

func TestTheReplyRefusesTextThatCannotGoIntoThePullRequest(t *testing.T) {
	for _, bad := range []string{
		"/Users/someone/work を調べた", "/var/folders/ab/user/T/loopctl-formal/ に出力なし", "出力は~/work/out にある", "コミット 1a2b3c4d5e を調べた", "性質は証明されました", "正しいと保証します", "It is proved.", "Proven safe", "実装が正しいことを証明しました", "設計の正しさの証明です", "This is a proof.",
	} {
		for key, check := range map[string]shapeFormalFields{
			"reason":      shapeFormalEdited("reason", bad),
			"range":       shapeFormalEdited("range", bad),
			"not_checked": shapeFormalEdited("not_checked", []any{bad}),
			"properties":  shapeFormalEdited("properties", []any{shapeFormalFields{"text": bad, "criterion": "c1", "test": "lock/a_test.go"}}),
		} {
			if said := shapeFormalSaid(t, shapeFormalReply(check, "")); !strings.Contains(said, "design.formal_check."+key) {
				t.Errorf("%s の %q を断らない: %s", key, bad, said)
			}
		}
	}
}

func TestOnlyTheAutoShapeKnowsTheFormalCheck(t *testing.T) {
	reply := shapeFormalReply(shapeFormalWhole(), "")
	if _, problems := Check(domain.StepDesign, reply); len(problems) == 0 {
		t.Error("off の返答の形が formal_check を受けた")
	}
	if _, problems := Check(domain.StepDesign, shapeFormalReply(nil, "")); len(problems) != 0 {
		t.Errorf("off の返答が通らない: %q", problems)
	}
	step, problems := CheckFormalSkippedAt("/loop/design.md", "", message.Japanese)(domain.StepDesign, reply)
	if len(problems) != 0 || step.Design.FormalCheck != nil {
		t.Errorf("エンジンが飛ばす試行で、返答の formal_check を捨てて通さない: %q", problems)
	}
	off, _ := SketchIn(domain.StepDesign, message.Japanese)
	auto, _ := SketchFormalIn(domain.StepDesign, message.Japanese)
	if strings.Contains(off, "formal_check") || !strings.Contains(auto, `"formal_check": {`) {
		t.Errorf("返答の見本が違う:\n%s\n%s", off, auto)
	}
}
