//declscope:core

// WHY: env や nice などの前置きを剥がさずに比べると、独立レビューと同じ CLI の代わりの席を断れない
package settings

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type wrapper struct {
	flags    []string
	valued   []string
	split    []string
	operands int
	assigns  bool
	numeric  bool
}

var wrappers = map[string]wrapper{
	"env": {flags: []string{"-i", "--ignore-environment", "-0", "--null", "-v", "--debug", "-"},
		valued: []string{"-u", "--unset", "-C", "--chdir", "-P"}, split: []string{"-S", "--split-string"}, assigns: true},
	"nice":    {valued: []string{"-n", "--adjustment"}, numeric: true},
	"timeout": {flags: []string{"--preserve-status", "--foreground", "-v", "--verbose", "-f", "-p"}, valued: []string{"-s", "--signal", "-k", "--kill-after"}, operands: 1},
	"stdbuf":  {valued: []string{"-i", "--input", "-o", "--output", "-e", "--error"}},
	"nohup":   {},
	"command": {flags: []string{"-p"}},
	"exec":    {flags: []string{"-c", "-l"}, valued: []string{"-a"}},
}

var numericFlag = regexp.MustCompile(`^-\d+$`)

func Program(command string) string {
	words := programWords(command)
	if len(words) == 0 {
		return ""
	}
	return filepath.Base(words[0])
}

func programWords(command string) []string {
	words, ok := shellWords(command), true
	for ok && len(words) > 0 {
		spec, isWrapper := wrappers[filepath.Base(words[0])]
		if !isWrapper {
			return words
		}
		words, ok = strip(spec, words[1:])
	}
	return nil
}

func strip(spec wrapper, words []string) ([]string, bool) {
	valued := append(append([]string(nil), spec.valued...), spec.split...)
	for done := false; len(words) > 0 && !done; {
		var ok bool
		if words, done, ok = step(spec, valued, words[0], words[1:]); !ok {
			return nil, false
		}
	}
	if len(words) < spec.operands {
		return nil, false
	}
	return words[spec.operands:], true
}

func step(spec wrapper, valued []string, word string, rest []string) (next []string, done, ok bool) {
	switch {
	case word == "--":
		return rest, true, true
	case spec.assigns && !strings.HasPrefix(word, "-") && strings.Contains(word, "="):
		return rest, false, true
	case slices.Contains(spec.flags, word):
		return rest, false, true
	case slices.Contains(valued, word):
		if len(rest) == 0 {
			return nil, false, false
		}
		if slices.Contains(spec.split, word) {
			return append(shellWords(rest[0]), rest[1:]...), false, true
		}
		return rest[1:], false, true
	case strings.HasPrefix(word, "--") && strings.Contains(word, "=") && slices.Contains(valued, strings.SplitN(word, "=", 2)[0]):
		name, value, _ := strings.Cut(word, "=")
		if slices.Contains(spec.split, name) {
			return append(shellWords(value), rest...), false, true
		}
		return rest, false, true
	case !strings.HasPrefix(word, "--") && len(word) > 2 && slices.Contains(valued, word[:2]):
		if slices.Contains(spec.split, word[:2]) {
			return append(shellWords(word[2:]), rest...), false, true
		}
		return rest, false, true
	case spec.numeric && numericFlag.MatchString(word):
		return rest, false, true
	case strings.HasPrefix(word, "-"):
		return nil, false, false
	}
	return append([]string{word}, rest...), true, true
}

func shellWords(command string) []string {
	var words []string
	var cur []rune
	var quote rune
	started := false
	for _, r := range command {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur = append(cur, r)
			}
		case r == '\'' || r == '"':
			quote, started = r, true
		case r == ' ' || r == '\t' || r == '\n':
			if started || len(cur) > 0 {
				words = append(words, string(cur))
				cur, started = nil, false
			}
		default:
			cur = append(cur, r)
		}
	}
	if started || len(cur) > 0 {
		words = append(words, string(cur))
	}
	return words
}

// WHY: claude との完全一致にすると、claude-headless などのラッパーに経過の出力が足されない
func IsClaude(command string) bool {
	return strings.HasPrefix(Program(command), ClaudeName)
}

func (s Settings) TakesModel(command string) bool {
	return IsClaude(command) || slices.Contains(s.Compatible, Program(command))
}

// WHY: モデルを受けないコマンドの実行では、記録のモデルは設定の値で、動いた物の名でない
func (s Settings) Reviewer() string {
	if s.TakesModel(s.Review) {
		return ""
	}
	return Program(s.Review)
}

const (
	ClaudeName       = "claude"
	StreamFormat     = "stream-json"
	outputFormatFlag = "--output-format"
)

func OutputFormat(command string) (value string, ok bool) {
	words := shellWords(command)
	for i, w := range words {
		switch {
		case w == outputFormatFlag:
			value, ok = "", true
			if i+1 < len(words) {
				value = words[i+1]
			}
		case strings.HasPrefix(w, outputFormatFlag+"="):
			value, ok = strings.TrimPrefix(w, outputFormatFlag+"="), true
		}
	}
	return value, ok
}
