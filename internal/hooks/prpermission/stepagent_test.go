package prpermission

import (
	"strings"
	"testing"
)

var stepAgent = map[string]string{"LOOP_STEP_AGENT": "1"}

var refusedForStepAgents = []string{
	"gh pr merge 1",
	"gh pr ready 1",
	"gh pr ready 1 --undo",
	"gh -R owner/name pr merge 1",
	"gh pr -R owner/name merge 1",
	"gh pr --repo owner/name ready",
	"gh pr merge --repo=owner/name 1 --squash",
	"/usr/local/bin/gh pr merge 1",
	`"gh" pr merge 1`,
	"ls && gh pr merge 1",
	"false || gh pr merge 1",
	"ls; gh pr merge 1",
	"echo 1 | gh pr merge",
	"sleep 1 & gh pr merge 1",
	"ls\ngh pr merge 1",
	"(gh pr merge 1)",
	"echo $(gh pr merge 1)",
	`echo "$(gh pr merge 1)"`,
	"echo `gh pr merge 1`",
	`echo "a: $(true) $(gh pr ready 2)"`,
	"gh pr -Rowner/name merge 1",
	"env gh pr merge 1",
	"env -i FOO=bar gh pr merge 1",
	"command gh pr merge 1",
	"nohup gh pr merge 1",
	"time -p gh pr merge 1",
	"exec gh pr merge 1",
	"FOO=bar gh pr merge 1",
	"if true; then gh pr merge 1; fi",
	"gh pr \\\nmerge 1",
	"gh pr merge 1>out.log",
	"cat <<EOF\nbody\nEOF\ngh pr merge 1",
	"gh api -X PUT repos/owner/name/pulls/1/merge",
	"gh api repos/owner/name/pulls/1/merge?x=1 --method PUT",
	`gh api graphql -f query='mutation { mergePullRequest(input: {}) { clientMutationId } }'`,
	`gh api graphql -f query='mutation { markPullRequestReadyForReview(input: {}) { clientMutationId } }'`,
	`gh api graphql -f query="mutation { enablePullRequestAutoMerge(input: {}) { clientMutationId } }"`,
	"gh pr merge 1 --body 'x",
	`bash -c "gh pr ready 1`,
	`bash -c "gh pr ready 1"`,
	"zsh -lc 'cd app && gh pr merge 1'",
	"cat <<EOF\ngh pr merge 1",
	"cat <<< word\ngh pr merge 1",
}

var passedForStepAgents = []string{
	`rg "gh pr merge"`,
	"grep -c 'gh pr merge' a.md",
	"echo 'gh pr merge 1; gh pr ready 1'",
	`git commit -m "gh api の mergePullRequest を断る"`,
	`git commit -m "gh pr merge を断る"`,
	`git commit -m "a; gh pr merge 1"`,
	"git commit -m \"$(cat <<'EOF'\nfix: it's (not) run\ngh pr merge 1\nEOF\n)\"",
	"cat <<-END > note.md\n\tgh pr ready 1\n\tEND\nls",
	"cat <<< 'gh pr merge'",
	"gh pr view 1",
	"gh pr list --search merge",
	"gh pr checks 1",
	"gh pr create --draft --title merge --body-file b.md",
	"gh issue create --title ready --body-file b.md",
	"gh api repos/owner/name/pulls/1",
	"gh api repos/owner/name/merges",
	`gh api graphql -f query='mutation { convertPullRequestToDraft(input: {}) { clientMutationId } }'`,
	"git merge main",
	"echo 'gh",
	"",
}

func denied(out string) bool { return strings.Contains(out, `"permissionDecision": "deny"`) }

func TestAStepAgentCannotMergeOrLiftADraft(t *testing.T) {
	for _, command := range refusedForStepAgents {
		for _, allow := range []string{"", "0"} {
			env := map[string]string{"LOOP_STEP_AGENT": "1", "LOOP_ALLOW_MERGE": allow}
			if out := run(t, env, inside, command); !denied(out) || !strings.Contains(out, stepAgentReason) {
				t.Errorf("%q（LOOP_ALLOW_MERGE=%q）: 断らない: %q", command, allow, out)
			}
		}
	}
	for _, command := range passedForStepAgents {
		if out := run(t, stepAgent, inside, command); denied(out) {
			t.Errorf("%q: 断ってはいけない: %q", command, out)
		}
	}
}

func TestACommandCutAnywhereIsStillRead(t *testing.T) {
	for _, command := range append(append([]string{`echo \`, "cat <<a <<b\na"}, refusedForStepAgents...), passedForStepAgents...) {
		for i := range command {
			run(t, stepAgent, inside, command[:i+1])
		}
	}
}

func TestASessionOrAnAllowedMergeDecidesAsBefore(t *testing.T) {
	commands := append(append([]string(nil), refusedForStepAgents...), passedForStepAgents...)
	for _, command := range commands {
		for _, allow := range []string{"", "1"} {
			env := map[string]string{"LOOP_ALLOW_MERGE": allow}
			before := run(t, env, inside, command)
			if denied(before) {
				t.Errorf("%q（対話・LOOP_ALLOW_MERGE=%q）: 断った: %q", command, allow, before)
			}
			env["LOOP_STEP_AGENT"] = "0"
			if out := run(t, env, inside, command); out != before {
				t.Errorf("%q: LOOP_STEP_AGENT=0 で変わった: %q と %q", command, out, before)
			}
			env["LOOP_STEP_AGENT"] = "1"
			if out := run(t, env, inside, command); allow == "1" && out != before {
				t.Errorf("%q: LOOP_ALLOW_MERGE が有効なのに変わった: %q と %q", command, out, before)
			}
		}
	}
}
