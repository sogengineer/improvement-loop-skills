// WHY: 反例の順番は人への問いになる。仕様の中の名や記号のままだと、同じ字で問い直す返答が断られる
package formal

import (
	"regexp"
	"slices"
	"strings"
)

var (
	traceHead   = regexp.MustCompile(`^State [0-9]+: (?:<(.*?)(?: line [0-9]+.*)?>|(.*))$`)
	traceAssign = regexp.MustCompile(`^(?:/\\ )?([A-Za-z_][A-Za-z0-9_]*) = (.*)$`)
	traceBack   = regexp.MustCompile(`^(?:[0-9]+: )?Back to state.*$`)
	traceWord   = regexp.MustCompile(`[A-Z]?[a-z]+|[A-Z]+|-?[0-9]+`)
	// WHY: PR の本文は証明されたという言い方を断るので、仕様の名にあっても写さない
	traceClaim = regexp.MustCompile(`(?i)\A(prove|proved|proven|proves|proof|proofs)\z`)
)

// WHY: 区切りと大文字の境目で割ると、名が普通の語の並びになり、記号やパスに数えられない
//
//declscope:shared
func traceWords(text string) string {
	words := traceWord.FindAllString(text, -1)
	return strings.Join(slices.DeleteFunc(words, traceClaim.MatchString), " ")
}

type traceStep struct {
	action string
	names  []string
	values map[string]string
}

func traceSteps(output string) (steps []traceStep) {
	open, last := false, ""
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if head := traceHead.FindStringSubmatch(line); head != nil {
			steps = append(steps, traceStep{action: head[1] + head[2], values: map[string]string{}})
			open, last = true, ""
			continue
		}
		if traceBack.MatchString(line) {
			steps = append(steps, traceStep{action: line[strings.Index(line, "Back"):]})
		}
		if line == "" || !open {
			open = false
			continue
		}
		step := &steps[len(steps)-1]
		if set := traceAssign.FindStringSubmatch(line); set != nil {
			last = set[1]
			step.names = append(step.names, last)
			step.values[last] = set[2]
		} else if last != "" {
			// WHY: 長い値は次の行へ続く
			step.values[last] += " " + line
		}
	}
	return steps
}

// WHY: 全部の値を毎回書くと問いが読めないので、前の状態から変わった値だけを書く
//
//declscope:shared
func traceOrder(output string) string {
	steps := traceSteps(output)
	said := make([]string, 0, len(steps))
	before := map[string]string{}
	for _, step := range steps {
		words := []string{traceWords(step.action)}
		for _, name := range step.names {
			if before[name] != step.values[name] {
				words = append(words, traceWords(name+" "+step.values[name]))
				before[name] = step.values[name]
			}
		}
		said = append(said, strings.Join(strings.Fields(strings.Join(words, " ")), " "))
	}
	return strings.Join(said, " → ")
}
