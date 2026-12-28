//declscope:core

package propertyguard

import (
	"errors"
	"io"
	"regexp"

	"github.com/sogengineer/improvement-loop-skills/internal/hooks/hookio"
)

const (
	sp           = hookio.SpaceClass
	planRel      = "tools/check-plan.json"
	ledgerPrefix = "tools/property-ledger/"
	hookFiles    = `improvement-loop-guards/(?:[^/]+/)*hooks/(?:property-guard\.py|hooks\.json)`
	testRel      = `(?:skills/improvement-loop/loopctl/tests/|tests/)test_[a-z0-9_]*(?:propert|replay)[a-z0-9_]*\.py` +
		`|plugins/improvement-loop-guards/hooks/test_property_guard\.py|(?:[^/]+/)*[a-z0-9_]*(?:propert|replay)[a-z0-9_]*_test\.go`
	cfgRel      = `(?:skills/improvement-loop/loopctl/formal/tla|internal/runner/spec)/[^/]+\.cfg`
	tlaRel      = `(?:skills/improvement-loop/loopctl/formal/tla|internal/runner/spec)/[^/]+\.tla`
	guardedName = `(?:test_[a-z0-9_]*(?:propert|replay)[a-z0-9_]*\.py|property_kit\.py|run_parallel\.py|check_plan\.py` +
		`|property_(?:ledger|mutants)\.py)`
	humanWay = "人が変えるには、人が自分の端末・エディタで直す（フックはエージェントのセッションにだけかかる）か、" +
		"人が LOOP_PROPERTY_EDIT=1 を付けて起こした対話のセッションで直す"
)

var fullRels = []string{"tools/property_ledger.py", "tools/property_mutants.py", "tools/check_plan.py",
	"skills/improvement-loop/loopctl/tests/property_kit.py", "skills/improvement-loop/loopctl/tests/run_parallel.py",
	"tools/property-ledger/retired.json", "plugins/improvement-loop-guards/hooks/property-guard.py",
	"plugins/improvement-loop-guards/hooks/hooks.json", "tools/findings-ledger/kinds.json",
	"tools/findings-ledger/checks.json", "internal/devtools/budget/budget.json", "internal/devtools/checkplan/select.go",
	"internal/devtools/checkplan/table.go", "internal/devtools/ledger/verify.go", "internal/devtools/ledger/plan.go",
	"internal/devtools/ledger/property.go", "internal/devtools/ledger/mutants.go", "internal/devtools/ledger/main.go",
	"internal/engine/interface/contractcli/testdata/contract.json", "cmd/loopctl/dev.go", "tools/gorules/no-origin.json",
	"plugins/improvement-loop-guards/bin/loopctl-hook", "plugins/improvement-loop-guards/bin/install"}

type kindPattern struct {
	name             string
	rooted, unrooted *regexp.Regexp
}

var (
	kindOrder     = []string{"full", "plan", "ledger", "test", "cfg", "tla"}
	kindPatterns  = buildKinds()
	settingsFile  = regexp.MustCompile(`(?:^|/)\.claude/settings[^/]*\.json\n?$`)
	installedHook = regexp.MustCompile(`(?:^|/)` + hookFiles + `\n?$`)
	nameAt        = regexp.MustCompile(`^` + guardedName)
	hookFilesText = regexp.MustCompile(hookFiles)
	tlaDirText    = regexp.MustCompile(`(?:skills/improvement-loop/loopctl/formal/tla|internal/runner/spec)/[^/]+\.(?:cfg|tla)`)
	extraMarkers  = []string{"property-ledger", "property_kit", "property-guard", "run_parallel.py", "check-plan.json", "_test.go",
		".claude/settings", "retired.json", "hooks.json", "claude_plugin_root", "findings-ledger"}
	readCommands = setOf("cat", "head", "tail", "grep", "egrep", "fgrep", "rg", "ls", "wc", "nl", "stat", "diff", "cmp",
		"echo", "pwd", "true", "test", "[")
	gitRead     = setOf("diff", "log", "show", "status", "blame", "ls-files", "rev-parse", "rev-list", "cat-file", "shortlog")
	readScripts = setOf("check_plan.py", "tla_check.py", "run_parallel.py")
	gateScripts = map[string]string{"property_ledger.py": "verify", "property_mutants.py": "run"}
	readTools   = setOf("checkplan", "tlacheck")
	gateArgs    = map[string]string{"property": "verify", "mutants": "run", "findings": "verify"}
	writeFlags  = setOf("o", "c", "trace", "outputdir", "exec", "toolexec", "fuzz", "overlay")
	wrappers    = setOf("env", "command", "exec", "nohup", "time", "sudo", "nice", "xargs")
	shells      = setOf("bash", "sh", "zsh")
	envPrefix   = regexp.MustCompile(`^PROPERTY_[A-Z_]+=` + hookio.NotSpaceClass + `*\n?$`)
	cleanPath   = regexp.MustCompile(`^[\p{L}\p{N}_./@+\-]+\n?$`)
	redirect    = regexp.MustCompile(`^[0-9]*[<>]+[|&]?`)
	fdRedirect  = regexp.MustCompile(`\p{Nd}*>&\p{Nd}+|\p{Nd}*>` + sp + `*/dev/null`)
	slashes     = regexp.MustCompile(`/+`)
	dotSegment  = regexp.MustCompile(`/\./`)
	tlaBlock    = regexp.MustCompile(`(?s)\(\*.*?\*\)`)
	tlaLine     = regexp.MustCompile(`\\\*[^\n]*`)
	tlaStart    = regexp.MustCompile(`^[ \t]*([A-Za-z_]` + hookio.WordClass + `*)[ \t]*(?:\([^)]*\))?[ \t]*==(.*)$`)
	tlaBreak    = regexp.MustCompile(`^[ \t]*(?:VARIABLES?|CONSTANTS?|EXTENDS|INSTANCE|ASSUME|THEOREM|LOCAL|-{4,}|={4,})`)
	deadlockOff = regexp.MustCompile(`(?i)CHECK_DEADLOCK` + sp + `+FALSE`)
	cfgKeywords = setOf("INIT", "NEXT", "SPECIFICATION", "INVARIANT", "INVARIANTS", "PROPERTY", "PROPERTIES", "CONSTANT",
		"CONSTANTS", "CONSTRAINT", "CONSTRAINTS", "ACTION_CONSTRAINT", "ACTION_CONSTRAINTS", "SYMMETRY",
		"VIEW", "ALIAS", "POSTCONDITION", "CHECK_DEADLOCK")
	cfgChecked     = setOf("INVARIANT", "INVARIANTS", "PROPERTY", "PROPERTIES")
	requiredChecks = []string{"U1", "U2", "M1"}
)

// WHY: cwd が文字列でないときに落ちると、フックは道具を止められず通るので、断る判定を返す
var errCwdNotText = errors.New("cwd が文字列でない")

const cwdNotTextReason = "作業ディレクトリ（cwd）が文字列で渡らず、守りのファイルに触れるかを確かめられないので断る。"

func projectCwd(payload map[string]any) (string, error) {
	cwdValue := hookio.Get(payload, "cwd", nil)
	cwd, err := hookio.Getwd()
	if err != nil {
		return "", err
	}
	if !hookio.Truthy(cwdValue) {
		return cwd, nil
	}
	if text, isText := cwdValue.(string); isText {
		return text, nil
	}
	return "", errCwdNotText
}

func Main(stdin []byte, env hookio.Env, stdout, _ io.Writer) (int, error) {
	v, ok := hookio.Load(stdin)
	if !ok {
		return 0, nil
	}
	if env["LOOP_PROPERTY_EDIT"] == "1" {
		return 0, nil
	}
	payload, err := hookio.MustDict(v)
	if err != nil {
		return 0, err
	}
	var reason string
	switch tool, _ := hookio.Get(payload, "tool_name", "").(string); tool {
	case "Bash":
		reason, err = bashDecision(payload)
		if err != nil {
			return 0, err
		}
	case "Edit", "Write", "MultiEdit", "NotebookEdit":
		reason, err = editDecision(payload)
		if err != nil {
			return 0, err
		}
	}
	if reason != "" {
		return 0, hookio.Print(stdout, hookio.Deny(reason))
	}
	return 0, nil
}
