//declscope:core

package propertyguard

import (
	"errors"
	"fmt"

	"github.com/sogengineer/improvement-loop-skills/internal/hooks/hookio"
)

func editDecision(payload map[string]any) (string, error) {
	tool, _ := hookio.Get(payload, "tool_name", "").(string)
	input, err := hookio.MustDict(hookio.Or(hookio.Get(payload, "tool_input", nil), map[string]any{}))
	if err != nil {
		return "", err
	}
	rawPath := hookio.Or(hookio.Get(input, "file_path", nil), hookio.Get(input, "notebook_path", nil), "")
	if !hookio.Truthy(rawPath) {
		return "", nil
	}
	path, err := hookio.Str(rawPath)
	if err != nil {
		return "", err
	}
	cwd, err := projectCwd(payload)
	if errors.Is(err, errCwdNotText) {
		return cwdNotTextReason + humanWay, nil
	}
	if err != nil {
		return "", err
	}
	kind, err := classify(path, cwd)
	if err != nil || kind == "" {
		return "", err
	}
	absolute := path
	if !hookio.IsAbs(path) {
		absolute = hookio.Join(cwd, path)
	}
	if kind == "unreadable" {
		return fmt.Sprintf("性質の台帳が読めないので、固定の一覧で断る（%s）。%s", path, humanWay), nil
	}
	if kind == "full" || tool == "NotebookEdit" {
		return fmt.Sprintf("`%s` は性質の守りの本体（検査の口・通過判定・フック・設定・引退の記録・指摘の台帳の種類の一覧と守りの登録）で、エージェントは変えられない。%s", path, humanWay), nil
	}
	reason, err := editReason(tool, kind, input, absolute)
	if err != nil || reason == "" {
		return "", err
	}
	return fmt.Sprintf("`%s`: %s。%s", path, reason, humanWay), nil
}

func editReason(tool, kind string, input map[string]any, absolute string) (string, error) {
	old, hasOld, err := readOld(absolute)
	if err != nil {
		return "", err
	}
	newValue, ok, err := newContent(tool, input, old, hasOld)
	if err != nil || !ok {
		return "", err
	}
	switch kind {
	case "ledger":
		return ledgerReason(old, hasOld, newValue)
	case "cfg":
		return cfgReason(old, hasOld, newValue)
	}
	if kind == "tla" && !hasOld {
		return "", nil
	}
	text, err := hookio.Str(newValue)
	if err != nil {
		return "", err
	}
	switch kind {
	case "tla":
		return tlaReason(old, text), nil
	case "test":
		return testReason(absolute, old, hasOld, text), nil
	}
	return planReason(old, hasOld, text, absolute)
}
