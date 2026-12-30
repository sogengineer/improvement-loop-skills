// WHY: off のループの返答の形は1字も変えられないので、formal_check を足した形を別に組む
package reply

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const (
	shapeFormalKey         = "formal_check"
	shapeFormalChecked     = "checked"
	shapeFormalNotNeeded   = "not_needed"
	shapeFormalSkipped     = "skipped"
	shapeFormalStateFixed  = "fixed"
	shapeFormalStateOpen   = "open"
	shapeFormalStateAccept = "accepted"
)

var shapeFormalOverclaim = regexp.MustCompile(`(?i)証明($|[^書])|正しいと保証|正しさを保証|\bprov(e|ed|en|es)\b|\bproofs?\b`)

// WHY: PR の本文の見分け方は一時フォルダの一部を通す。そちらを広げると off のループの確かめが変わる
var shapeFormalLocal = regexp.MustCompile("(^|[^A-Za-z0-9._/-])(~|\\$[A-Z_]+|/(Users|home|private|tmp|var|opt|root|mnt|Volumes|workspaces?))/[^\\s\\x{FF08}\\x{FF09}()\\x{300C}\\x{300D}`]*")

//declscope:shared
type shapeFormalMode int

//declscope:shared
const (
	shapeFormalOff shapeFormalMode = iota
	shapeFormalAsked
	shapeFormalDropped
)

//declscope:shared
func shapeFormalOf(id domain.StepID, mode shapeFormalMode) (shape, bool) {
	known, ok := shapeOf(id)
	if !ok || id != domain.StepDesign || mode != shapeFormalAsked {
		return known, ok
	}
	known.body.fields = append(slices.Clone(known.body.fields), required(shapeFormalKey, shapeFormalNode()))
	base := known.rules
	known.rules = func(body map[string]any, asking bool) []message.Text {
		return append(base(body, asking), shapeFormalRules(body, asking)...)
	}
	return known, true
}

//declscope:shared
func shapeFormalForget(id domain.StepID, top map[string]any, mode shapeFormalMode) {
	if body, ok := top[string(id)].(map[string]any); ok && id == domain.StepDesign && mode == shapeFormalDropped {
		delete(body, shapeFormalKey)
	}
}

func shapeFormalHinted(max int, hint string) node { return node{kind: kindText, max: max, hint: hint} }

func shapeFormalNode() node {
	return object(
		required("verdict", oneOf(shapeFormalChecked, shapeFormalNotNeeded, shapeFormalSkipped)),
		required("reason", shapeFormalHinted(longMax, "。手順0の表のどの行に当たるかと、その訳")),
		optional("target", shapeFormalHinted(longMax, "。調べる対象。checked と skipped で要る")),
		optional("skip", oneOf("no_plugin", "no_docker", "collision", "denied", "time_limit")),
		optional("method", oneOf("tla", "lean", "both")),
		optional("range", shapeFormalHinted(longMax, "。置いた前提と大きさ。checked で要る")),
		optional("properties", listOf(object(
			required("text", prose(longMax)),
			required("criterion", prose(shortMax)),
			required("test", prose(shortMax))))),
		optional("counterexamples", listOf(object(
			required("order", shapeFormalHinted(longMax, "。起きる順番。open は問いの premise に収まる長さ")),
			required("state", oneOf(shapeFormalStateFixed, shapeFormalStateOpen, shapeFormalStateAccept)),
			required("criterion", prose(shortMax)),
			required("test", prose(shortMax))))),
		optional("not_checked", listOf(shapeFormalHinted(longMax, "。仕様に書かなかった動き"))))
}

func shapeFormalRules(body map[string]any, asking bool) []message.Text {
	check, ok := body[shapeFormalKey].(map[string]any)
	if !ok {
		return nil
	}
	problems := shapeFormalMissing(check)
	problems = append(problems, shapeFormalTestProblems(body, check)...)
	for i, row := range rowsOf(check, "counterexamples") {
		if row["state"] == shapeFormalStateOpen && !asking {
			problems = append(problems, message.New("design.formal_check.counterexamples[%d] が直っていない（open）のに questions が無い。設計を直して調べ直すか、直しきれなければ人に問う",
				"design.formal_check.counterexamples[%d] is still open but there are no questions. Fix the design and check again, or ask a person if it cannot be fixed", i))
		}
	}
	return append(problems, shapeFormalTextProblems(check)...)
}

// WHY: order はそのまま問いの premise になる。記号が残ると、残すと問い直す返答が断られ続ける
//
//declscope:shared
func shapeFormalOrderProblems(step *result.Step, l message.Language) (problems []message.Text) {
	if step == nil || step.Design == nil || step.Design.FormalCheck == nil {
		return nil
	}
	plain := plainProblems
	if l == message.English {
		plain = plainEnglishProblems
	}
	for i, row := range step.Design.FormalCheck.Counterexamples {
		problems = append(problems, plain(fmt.Sprintf("design.formal_check.counterexamples[%d].order", i), row.Order)...)
	}
	return problems
}

// WHY: 問いがあるだけで受けると、反例と関わりの無い問いで通り、残った順番が人に届かない
//
//declscope:shared
func shapeFormalAskProblems(top map[string]any, questions []map[string]any) []message.Text {
	body, _ := top[string(domain.StepDesign)].(map[string]any)
	check, _ := body[shapeFormalKey].(map[string]any)
	var open []string
	for _, row := range rowsOf(check, "counterexamples") {
		if order, _ := row["order"].(string); row["state"] == shapeFormalStateOpen {
			open = append(open, strings.TrimSpace(order))
		}
	}
	// WHY: 前提にほかの字があると、そこに書いた別の反例まで、同じ答えで残せることになる
	asked, wrong := false, false
	for _, q := range questions {
		if q["id"] != wrap.FormalQuestion {
			continue
		}
		premise, _ := q["premise"].(string)
		proceeds := slices.ContainsFunc(rowsOf(q, "choices"), func(c map[string]any) bool { return c["id"] == wrap.FormalProceed })
		asked, wrong = true, wrong || !proceeds || !slices.Contains(open, strings.TrimSpace(premise))
	}
	if !wrong && (asked || len(open) == 0) {
		return nil
	}
	return []message.Text{message.New("直っていない（open）反例を問うときは、id を %s にし、id が %s の選択肢を入れ、premise を open の反例の order と同じ字だけにする",
		"To ask about an open counterexample, set the id to %s, include a choice with the id %s, and make the premise exactly the order of an open counterexample", wrap.FormalQuestion, wrap.FormalProceed)}
}

func shapeFormalMissing(check map[string]any) []message.Text {
	need := map[any][]string{shapeFormalChecked: {"target", "method", "range", "properties", "not_checked"}, shapeFormalSkipped: {"target", "skip"}}
	var problems []message.Text
	for _, key := range need[check["verdict"]] {
		list, isList := check[key].([]any)
		if check[key] == nil || isList && len(list) == 0 {
			problems = append(problems, message.New("verdict が %s なので design.formal_check.%s が要る",
				"The verdict is %s, so design.formal_check.%s is required", check["verdict"], key))
		}
	}
	return problems
}

// WHY: 試験がスライスの files の外だと、実装で書けず、調べた性質が実際のコードで1度も確かめられない
func shapeFormalTestProblems(body, check map[string]any) []message.Text {
	var problems []message.Text
	criteria := idsOf(body, "criteria")
	for _, list := range []string{"properties", "counterexamples"} {
		for i, row := range rowsOf(check, list) {
			at := fmt.Sprintf("design.formal_check.%s[%d]", list, i)
			criterion, _ := row["criterion"].(string)
			test, _ := row["test"].(string)
			if !criteria[criterion] {
				problems = append(problems, message.New("%s.criterion の %s が design.criteria に無い",
					"%s.criterion has %s, which is not in design.criteria", at, criterion))
				continue
			}
			// WHY: `..` が残ると前方一致は通るのに、指すファイルはスライスの外になる
			declared := test == path.Clean(test) && slices.ContainsFunc(rowsOf(body, "slices"), func(s map[string]any) bool {
				return slices.Contains(stringsOf(s["criteria"]), criterion) && step.Covers(stringsOf(s["files"]), test)
			})
			if !declared {
				problems = append(problems, message.New("%s.test の %s が、条件 %s を持つスライスの files に無い",
					"%s.test is %s, which is not in the files of a slice that has criterion %s", at, test, criterion))
			}
		}
	}
	return problems
}

// WHY: これらの文はエンジンがそのまま PR に載せるので、載せられない物は返答の時点で断る
func shapeFormalTextProblems(check map[string]any) []message.Text {
	var problems []message.Text
	paths, hashes := wrap.LocalPatterns()
	look := func(path string, value any) {
		text, _ := value.(string)
		found := append(paths.FindAllString(text, -1), shapeFormalLocal.FindAllString(text, -1)...)
		for _, h := range hashes.FindAllString(text, -1) {
			if strings.ContainsAny(h, "0123456789") && strings.ContainsAny(h, "abcdefABCDEF") {
				found = append(found, h)
			}
		}
		if claim := shapeFormalOverclaim.FindString(text); claim != "" {
			found = append(found, claim)
		}
		for _, f := range found {
			problems = append(problems, message.New("%s に %q がある。手元の場所・ハッシュ・証明されたという言い方は書かない",
				"%s contains %q. Do not write local paths, hashes or claims that something was proved", path, f))
		}
	}
	for _, key := range []string{"reason", "target", "range"} {
		look("design.formal_check."+key, check[key])
	}
	for i, row := range rowsOf(check, "properties") {
		look(fmt.Sprintf("design.formal_check.properties[%d].text", i), row["text"])
	}
	for i, row := range rowsOf(check, "counterexamples") {
		look(fmt.Sprintf("design.formal_check.counterexamples[%d].order", i), row["order"])
	}
	for i, text := range stringsOf(check["not_checked"]) {
		look(fmt.Sprintf("design.formal_check.not_checked[%d]", i), text)
	}
	return problems
}
