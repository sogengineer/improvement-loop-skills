package reply

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestTheGuardOfAFixTakesOnlyAFileAndAName(t *testing.T) {
	reply := func(guard string) string {
		return "```loop-result\n" + `{"implement":{"handoff":{"files":["a.go"],"criteria_met":["c1"]},"guard_refused":["x"],` +
			`"replies":[{"finding":"f1","action":"fixed","evidence":"a.go","guard":` + guard + `}]}}` + "\n```"
	}
	res, problems := Check(domain.StepImplement, reply(`{"file":"a_test.go","name":"TestA"}`))
	if len(problems) > 0 || res.Implement.Replies[0].Guard.Name != "TestA" {
		t.Fatalf("ファイルと名のガードを断った %v", problems)
	}
	for _, bad := range []string{`{"file":"a_test.go","name":""}`, `{"file":"a_test.go","name":"TestA","command":"rm -rf /"}`, `"TestA"`} {
		if _, problems := Check(domain.StepImplement, reply(bad)); len(problems) == 0 || !strings.Contains(strings.Join(problems, "\n"), "guard") {
			t.Errorf("%s を受けた", bad)
		}
	}
}

func TestTheLintOfAFixTakesOnlyARuleAndItsFiles(t *testing.T) {
	reply := func(lint string) string {
		return "```loop-result\n" + `{"implement":{"handoff":{"files":["a.go"],"criteria_met":["c1"]},` +
			`"replies":[{"finding":"f1","action":"fixed","evidence":"a.go","lint":` + lint + `}]}}` + "\n```"
	}
	res, problems := Check(domain.StepImplement, reply(`{"rule":"no-bad","files":["rules/no-bad.js","eslint.config.js"]}`))
	if len(problems) > 0 || res.Implement.Replies[0].Lint.Rule != "no-bad" || len(res.Implement.Replies[0].Lint.Files) != 2 {
		t.Fatalf("規則と設定のファイルの lint を断った %v", problems)
	}
	for _, bad := range []string{`{"rule":"","files":["a.js"]}`, `{"rule":"no-bad","files":"a.js"}`, `{"rule":"no-bad","files":["a.js"],"command":"rm -rf /"}`, `"no-bad"`} {
		if _, problems := Check(domain.StepImplement, reply(bad)); len(problems) == 0 || !strings.Contains(strings.Join(problems, "\n"), "lint") {
			t.Errorf("%s を受けた", bad)
		}
	}
}
