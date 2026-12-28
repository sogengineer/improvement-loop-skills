//declscope:core

package dockertarget_test

import (
	"strings"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/devtools/tlacheck/dockertarget"
)

func scripted(answers map[string][2]any) dockertarget.Run {
	return func(args []string) (int, string) {
		answer, ok := answers[strings.Join(args, " ")]
		if !ok {
			return 1, "予定に無い呼び出し: " + strings.Join(args, " ")
		}
		return answer[0].(int), answer[1].(string)
	}
}

func TestResolvePrefersTheCurrentBuiltInBuilderOfTheContext(t *testing.T) {
	list := `{"Name":"other","Driver":"docker-container","Nodes":[{"Name":"ctx"}]}` + "\n" +
		`{"Name":"first","Driver":"docker","Nodes":[{"Name":"ctx","Endpoint":"unix"}]}` + "\n" +
		`{"Name":"ctx","Driver":"docker","Nodes":[]}` + "\n" + `{"Name":"cur","Driver":"docker","Current":true,"Nodes":[{"Endpoint":"ctx"}]}` + "\nnot json\n"
	target, problem := dockertarget.Resolve(scripted(map[string][2]any{
		"docker context show": {0, "ctx\n"}, "docker --context ctx buildx ls --format json": {0, list},
	}))
	if problem != "" || target.Context != "ctx" || target.Builder != "cur" {
		t.Fatalf("%+v %s", target, problem)
	}
}

func TestResolveExplainsEachFailure(t *testing.T) {
	cases := map[string]map[string][2]any{
		"今の Docker の context を確かめられない":    {"docker context show": {1, "boom"}},
		"builder の一覧を取れない":                {"docker context show": {0, "ctx"}, "docker --context ctx buildx ls --format json": {1, "no buildx"}},
		"組み込みの docker ドライバーの builder が無い": {"docker context show": {0, "ctx"}, "docker --context ctx buildx ls --format json": {0, `{"Name":"x","Driver":"docker-container"}`}},
	}
	for want, answers := range cases {
		if _, problem := dockertarget.Resolve(scripted(answers)); !strings.Contains(problem, want) {
			t.Fatalf("%q が無い: %s", want, problem)
		}
	}
	if _, problem := dockertarget.Resolve(scripted(map[string][2]any{"docker context show": {0, "a\nb"}})); problem == "" {
		t.Fatal("context が複数行なら断る")
	}
}

func TestEnvironmentDropsOnlyBuildxBuilder(t *testing.T) {
	t.Setenv("BUILDX_BUILDER", "x")
	t.Setenv("KEEP_ME", "1")
	joined := strings.Join(dockertarget.Environment(), "\n")
	if strings.Contains(joined, "BUILDX_BUILDER") || !strings.Contains(joined, "KEEP_ME=1") {
		t.Fatal("BUILDX_BUILDER だけを外す")
	}
}

func TestExecReturnsTheExitCodeAndOutput(t *testing.T) {
	if code, out := dockertarget.Exec([]string{"sh", "-c", "echo hi; exit 4"}); code != 4 || strings.TrimSpace(out) != "hi" {
		t.Fatalf("%d %q", code, out)
	}
	if code, _ := dockertarget.Exec([]string{"/nonexistent-binary"}); code != -1 {
		t.Fatalf("起こせないときは -1: %d", code)
	}
}
