//declscope:core

package checkplan

import (
	"bytes"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"sync"
)

const (
	failureSection = "## 落ちた検査"
	excerptTelling = 15
	excerptLast    = 10
	excerptRunes   = 300
)

// WHY: エンジンの抜粋を読むと、指紋がエンジンの変更のたびに変わり、道具がエンジンの infrastructure に依存する
var (
	terminalColor = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)
	tellingLine   = regexp.MustCompile(`[✗✘×]|\bFAIL\b|error TS\d+|##\[error\]|::error |(?:^|: )error:|Assertion\w*Error|^panic:` +
		`|^\s*[\p{L}\p{N}_./\-]+\.\w+:\d+`)
)

// WHY: 孫に管を渡した子の写しは止まらないことがあるので、控えの読み書きに鍵を掛ける
type transcript struct {
	mu        sync.Mutex
	out, errs bytes.Buffer
}

type keeper struct {
	mu   *sync.Mutex
	dst  io.Writer
	keep *bytes.Buffer
}

func (k keeper) Write(p []byte) (int, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	_, _ = k.keep.Write(p) // WHY: メモリへの書き足しは誤りを返さない
	return k.dst.Write(p)
}

func (s *transcript) tee(out, errs io.Writer) (keptOut, keptErrs io.Writer) {
	return keeper{mu: &s.mu, dst: out, keep: &s.out}, keeper{mu: &s.mu, dst: errs, keep: &s.errs}
}

func (s *transcript) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.out.Reset()
	s.errs.Reset()
}

func (s *transcript) excerpt(c command) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var lines []string
	for _, l := range strings.Split(s.out.String()+"\n"+s.errs.String(), "\n") {
		l = strings.TrimRight(terminalColor.ReplaceAllString(l, ""), " \r")
		if l != "" && !strings.HasPrefix(l, "$ (") {
			lines = append(lines, firstRunes(l, excerptRunes))
		}
	}
	tail := max(0, len(lines)-excerptLast)
	var telling []string
	for _, l := range lines[:tail] {
		if len(telling) < excerptTelling && tellingLine.MatchString(l) && !slices.Contains(telling, l) {
			telling = append(telling, l)
		}
	}
	// WHY: 改行を含むコマンドの2行目以降は字下げされず、見出しと同じ字ならエンジンが検査を取り違える
	head := firstRunes(strings.ReplaceAll(fmt.Sprintf("$ (%s) %s", c.Cwd, strings.Join(c.Argv, " ")), "\n", " "), excerptRunes)
	return append(append([]string{head}, telling...), lines[tail:]...)
}

type failedCheck struct {
	check string
	code  int
	lines []string
}

type heldCheck struct{ check, why string }

// WHY: エンジンが見出しの字で検査を分けるので、抜粋の行は字下げして見出しと取り違えさせない
func formatFailures(failed []failedCheck, held []heldCheck) string {
	lines := []string{failureSection, ""}
	for _, f := range failed {
		lines = append(lines, fmt.Sprintf("失敗: %s（終了コード %d）", f.check, f.code))
		for _, l := range f.lines {
			lines = append(lines, "  "+l)
		}
	}
	for _, h := range held {
		lines = append(lines, fmt.Sprintf("流していない: %s（%s）", h.check, h.why))
	}
	return strings.Join(lines, "\n")
}

// WHY: 成果の無いまま流すと、古い組み立てや依存で通った結果を控えてしまう
func heldBy(c check, reused bool, missing map[string]bool, installers []string, reinstall func(installer string) bool) string {
	if reused {
		return ""
	}
	if missing[c.Requires] {
		return c.Requires + " の成果が無い"
	}
	if !c.UsesDeps {
		return ""
	}
	for _, id := range installers {
		if missing[id] && !reinstall(id) {
			return id + " の依存が入っていない"
		}
	}
	return ""
}

// WHY: 依存を入れる検査は lint の違反でも落ちるので、入れ直しだけを流して依存の有無を確かめる
func reinstallOnce(checks map[string]check, run func(c command) int) func(installer string) bool {
	done := map[string]bool{}
	return func(installer string) bool {
		var cwd string
		if commands := checks[installer].Commands; len(commands) > 0 {
			cwd = commands[0].Cwd
		}
		ok, tried := done[cwd]
		if !tried {
			ok = run(command{Cwd: cwd, Argv: []string{"corepack", "pnpm", "install", "--frozen-lockfile", "--offline"}}) == 0
			done[cwd] = ok
		}
		return ok
	}
}
