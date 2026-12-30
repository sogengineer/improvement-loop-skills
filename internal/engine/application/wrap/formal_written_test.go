//declscope:core

package wrap

import (
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func TestAFormalTestThatWasNotWrittenIsRefused(t *testing.T) {
	passed, err := domain.NewJudgedEntry(domain.NewStamp(1, 1, "r1/t", 1), domain.NewRun(domain.StepDesign, domain.NewTarget("t", ""), 1), domain.GatePass, false,
		`{"design":{"slices":[{"id":"s1","files":["lock/"],"criteria":["c1"]}],"formal_check":{"properties":[{"criterion":"c1","test":"lock/a_test.go"}]}}}`)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		files []string
		ok    bool
	}{"試験が無い": {[]string{"lock/lock.go"}, false}, "試験がある": {[]string{"lock/lock.go", "lock/a_test.go"}, true}} {
		o := orderFor(domain.StepImplement)
		o.Round, o.Theme, o.Slice = 1, "t", "s1"
		r := newRig(nil, nil, nil)
		r.wt.files = c.files
		w := &work{d: r.deps, o: o, entries: []domain.Entry{passed}}
		out, err := w.unwrittenFormalTests()
		if err != nil || (len(out) == 0) != c.ok {
			t.Fatalf("%s: %v %v", name, out, err)
		}
	}
}
