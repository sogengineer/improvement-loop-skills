//declscope:core

package pullflow

import (
	"slices"
	"strconv"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
)

type ledgerCase struct {
	waiting, same, draft, pulling, needed, approved bool
	state                                           pulls.State
	conflict                                        pulls.Conflict
	checks                                          pulls.Checks
}

func ledgerCases() []ledgerCase {
	out := []ledgerCase{{}}
	cross := func(n int, set func(*ledgerCase, int)) {
		var next []ledgerCase
		for _, c := range out {
			for i := 0; i < n; i++ {
				one := c
				set(&one, i)
				next = append(next, one)
			}
		}
		out = next
	}
	states := []pulls.State{"open", "merged", "closed", "new"}
	conflicts := []pulls.Conflict{"none", "found", "unknown", "new"}
	checks := []pulls.Checks{"passed", "failed", "running", "none", "new"}
	cross(2, func(c *ledgerCase, i int) { c.waiting = i == 1 })
	cross(len(states), func(c *ledgerCase, i int) { c.state = states[i] })
	cross(2, func(c *ledgerCase, i int) { c.same = i == 1 })
	cross(2, func(c *ledgerCase, i int) { c.draft = i == 1 })
	cross(2, func(c *ledgerCase, i int) { c.pulling = i == 1 })
	cross(len(conflicts), func(c *ledgerCase, i int) { c.conflict = conflicts[i] })
	cross(len(checks), func(c *ledgerCase, i int) { c.checks = checks[i] })
	cross(2, func(c *ledgerCase, i int) { c.needed = i == 1 })
	cross(2, func(c *ledgerCase, i int) { c.approved = i == 1 })
	return out
}

func (c ledgerCase) stops() bool {
	return !c.waiting || c.state != "open" || !c.same || c.draft || c.pulling || c.conflict != "none" ||
		c.checks != "passed" && c.checks != "none" || c.needed && !c.approved
}

// WHY: 事実を当てる PR の位置を変え、ほかの PR が通っても1本も送らないことを見る
func (c ledgerCase) merges(numbers []int, target int) []string {
	w := newFakeWorld()
	asked := w.theme("t", numbers...)
	theme := w.themes["t"]
	theme.Waiting, theme.Pulling = c.waiting, c.pulling
	w.themes["t"] = theme
	w.needed = c.needed
	for _, n := range numbers {
		if n != target || c.approved {
			w.record.marks = append(w.record.marks, pulls.NewMark(1, fakeRepo, n, pulls.KindApprove, fakeHead(n), ""))
		}
	}
	pull := w.github.pulls[target]
	pull.State, pull.Draft, pull.Conflict = string(c.state), c.draft, string(c.conflict)
	if !c.same {
		pull.Head = "pushed"
	}
	w.github.checks[fakeHead(target)] = c.checks
	w.run(asked)
	return w.github.merges
}

func TestLedgerPBrd01(t *testing.T) {
	t.Log("P-BRD-01")
	for _, c := range ledgerCases() {
		for _, layout := range []struct {
			numbers []int
			target  int
		}{{[]int{1}, 1}, {[]int{1, 2}, 1}, {[]int{1, 2}, 2}} {
			var want []string
			if !c.stops() {
				for _, n := range layout.numbers {
					want = append(want, strconv.Itoa(n)+" "+fakeHead(n))
				}
			}
			if got := c.merges(layout.numbers, layout.target); !slices.Equal(got, want) {
				t.Fatalf("%+v の PR %d（全部で %v）: マージの命令が %v（%v のはず）", c, layout.target, layout.numbers, got, want)
			}
		}
	}
}

const (
	ledgerMerges = iota
	ledgerConflicts
	ledgerRefused
	ledgerUnsure
	ledgerUnsent
	ledgerKinds
)

func ledgerBatch(kinds []int, cancel bool) (*fakeWorld, []pulls.Result) {
	w := newFakeWorld()
	w.cancel = cancel
	requests := make([]Request, 0, len(kinds))
	for i, kind := range kinds {
		number := i + 1
		requests = append(requests, w.theme("t"+strconv.Itoa(number), number))
		switch kind {
		case ledgerConflicts:
			w.github.pulls[number].Conflict = "found"
		case ledgerUnsent:
			w.github.down[number] = true
		}
	}
	w.github.merge = func(number int) error {
		switch kinds[number-1] {
		case ledgerRefused:
			return errFake
		case ledgerUnsure:
			w.github.down[number] = true
			return nil
		}
		w.github.pulls[number].State = "merged"
		return nil
	}
	return w, w.run(requests...)
}

func ledgerWant(kinds []int) []pulls.Result {
	results := []pulls.Result{"merged", "conflict", "failed", "unsure", "unsent"}
	var out []pulls.Result
	stopped := false
	for _, kind := range kinds {
		if stopped {
			out = append(out, "unsent")
			continue
		}
		out = append(out, results[kind])
		stopped = kind == ledgerUnsure || kind == ledgerUnsent
	}
	return out
}

func TestLedgerPBrd06(t *testing.T) {
	t.Log("P-BRD-06")
	numbers := []int{1, 2, 3}
	for queued := 0; queued < 1<<len(numbers); queued++ {
		w := newFakeWorld()
		asked := w.theme("t", numbers...)
		for i, n := range numbers {
			w.github.pulls[n].Queue = queued>>i&1 == 1
		}
		want, sent := pulls.ResultQueue, 0
		if queued == 0 {
			want, sent = pulls.ResultMerged, len(numbers)
		}
		if got := w.run(asked); !slices.Equal(got, []pulls.Result{want}) || len(w.github.merges) != sent {
			t.Fatalf("マージキューの組 %03b: 結果 %v・命令 %v（%v・%d 回のはず）", queued, got, w.github.merges, want, sent)
		}
	}
}

func TestLedgerPBrd03(t *testing.T) {
	t.Log("P-BRD-03")
	for size, total := 1, ledgerKinds; size <= 6; size, total = size+1, total*ledgerKinds {
		for code := 0; code < total; code++ {
			kinds := make([]int, size)
			for i, rest := 0, code; i < size; i, rest = i+1, rest/ledgerKinds {
				kinds[i] = rest % ledgerKinds
			}
			if _, got := ledgerBatch(kinds, false); !slices.Equal(got, ledgerWant(kinds)) {
				t.Fatalf("%v: %v（%v のはず）", kinds, got, ledgerWant(kinds))
			}
			w, got := ledgerBatch(kinds, true)
			if len(w.github.calls) != 0 {
				t.Fatalf("%v: 本人確認をやめたのに GitHub の口を呼んだ: %v", kinds, w.github.calls)
			}
			if len(got) != size || slices.ContainsFunc(got, func(r pulls.Result) bool { return r != "unsent" }) {
				t.Fatalf("%v: やめた組の結果が %v", kinds, got)
			}
		}
	}
}

const (
	orderRequire = iota
	orderWithdraw
	orderRebase
	orderPush
	orderFail
	orderClose
	orderDown
	orderKinds
)

const (
	replyDone = iota
	replyRefused
	replyLater
	replyLost
	replySlow
	replyKinds
)

type orderStep struct{ at, kind, pr int }

type orderCase struct {
	needed  bool
	replies []int
	steps   []orderStep
}

// WHY: Approve の効きは Look や approval を使わず、受け付けた操作から別に数える
type orderRun struct {
	w          *fakeWorld
	got        []pulls.Result
	points     int
	into       map[int]string
	unapproved map[int]bool
	withdrawn  map[int]bool
	changed    bool
}

func (c orderCase) run() *orderRun {
	w := newFakeWorld()
	r := &orderRun{w: w, into: map[int]string{}, unapproved: map[int]bool{}, withdrawn: map[int]bool{}}
	w.needed = c.needed
	requests := make([]Request, 0, len(c.replies))
	for i := range c.replies {
		n := i + 1
		requests = append(requests, w.theme("t"+strconv.Itoa(n), n))
		w.record.marks = append(w.record.marks, pulls.NewMark(1, fakeRepo, n, pulls.KindApprove, fakeHead(n), ""))
	}
	w.event = func() {
		for _, step := range c.steps {
			if step.at == r.points {
				r.apply(requests, step)
			}
		}
		r.points++
	}
	later := r.answer(c.replies)
	r.got = w.run(requests...)
	w.event = nil
	for _, n := range *later {
		r.enter(n)
	}
	return r
}

func (r *orderRun) apply(requests []Request, step orderStep) {
	w, pull := r.w, r.w.github.pulls[step.pr]
	switch {
	case step.kind == orderRequire:
		r.operate(func() string {
			return w.flow.SwitchApprove(fakeRepo, func() error {
				w.needed = true
				return nil
			})
		})
	case step.kind == orderWithdraw:
		asked := requests[step.pr-1]
		if r.operate(func() string { return w.flow.Act(asked.Loop, asked.Lane, actWithdraw, asked.Pulls) }) {
			r.withdrawn[step.pr] = true
		}
	case step.kind == orderDown:
		w.github.down[step.pr] = true
	case pull.State != "open": // WHY: GitHub は、入った PR と閉じた PR を書き換えない
	case step.kind == orderRebase:
		pull.Base = "release"
	case step.kind == orderPush:
		pull.Head = "pushed"
	case step.kind == orderFail:
		w.github.checks[fakeHead(step.pr)] = pulls.ChecksFailed
	case step.kind == orderClose:
		pull.State = "closed"
	}
}

func (r *orderRun) operate(op func() string) bool {
	marks, needed := len(r.w.record.marks), r.w.needed
	done := op() == actRecorded
	if !done && (len(r.w.record.marks) != marks || r.w.needed != needed) {
		r.changed = true
	}
	return done
}

func (r *orderRun) enter(n int) bool {
	pull := r.w.github.pulls[n]
	if pull.State != "open" || pull.Head != fakeHead(n) || pull.Draft || pull.Conflict != "none" {
		return false
	}
	pull.State = "merged"
	r.into[n] = pull.Base
	r.unapproved[n] = r.w.needed && r.withdrawn[n]
	return true
}

func (r *orderRun) answer(replies []int) *[]int {
	later, slow, waited := &[]int{}, 0, 0
	r.w.onWait = func() {
		if waited++; slow != 0 && waited == 2 {
			r.enter(slow)
		}
	}
	r.w.github.merge = func(n int) error {
		switch replies[n-1] {
		case replyRefused:
			return errFake
		case replyLater:
			*later = append(*later, n)
			return errLost
		case replyLost:
			r.enter(n)
			return errLost
		case replySlow:
			slow, waited = n, 0
			return nil
		}
		if !r.enter(n) {
			return errFake
		}
		return nil
	}
	return later
}

func orderExtend(try func(orderCase) *orderRun, c orderCase, from, left int) {
	r := try(c)
	if left == 0 {
		return
	}
	for at := from; at < r.points; at++ {
		for code := 0; code < orderKinds*len(c.replies); code++ {
			step := orderStep{at: at, kind: code % orderKinds, pr: code/orderKinds + 1}
			if step.kind == orderRequire && step.pr > 1 {
				continue
			}
			next := c
			next.steps = append(slices.Clone(c.steps), step)
			orderExtend(try, next, at, left-1)
		}
	}
}

func orderSweep(t *testing.T, broken func(*orderRun) string) {
	t.Helper()
	count := 0
	try := func(c orderCase) *orderRun {
		r := c.run()
		count++
		if why := broken(r); why != "" {
			t.Fatalf("%+v: %s（結果 %v・命令 %v）", c, why, r.got, r.w.github.merges)
		}
		return r
	}
	for code := 0; code < 2*replyKinds; code++ {
		needed, first := code >= replyKinds, code%replyKinds
		orderExtend(try, orderCase{needed: needed, replies: []int{first}}, 0, 2)
		for second := 0; second < replyKinds; second++ {
			orderExtend(try, orderCase{needed: needed, replies: []int{first, second}}, 0, 1)
		}
	}
	t.Logf("%d 通り", count)
}

func TestLedgerPBrd07(t *testing.T) {
	t.Log("P-BRD-07")
	orderSweep(t, func(r *orderRun) string {
		stopped := false
		for i, got := range r.got {
			sent := slices.Contains(r.w.github.merges, strconv.Itoa(i+1)+" "+fakeHead(i+1))
			switch {
			case stopped && (sent || got != "unsent"):
				return "確かめられない PR の後に送った"
			case got == "unsure":
				stopped = true
			case (got == "merged" || got == "elsewhere") != (r.into[i+1] != ""):
				return "結果の語が、入ったかどうかと違う"
			}
		}
		return ""
	})
}

func TestLedgerPBrd08(t *testing.T) {
	t.Log("P-BRD-08")
	orderSweep(t, func(r *orderRun) string {
		if r.changed {
			return "断った操作が何かを変えた"
		}
		for n, unapproved := range r.unapproved {
			if unapproved && r.into[n] == "main" && r.got[n-1] != "unsure" {
				return "受け付けた切り替えと取り消しが、入る時に効いていない"
			}
		}
		return ""
	})
}

func TestLedgerPBrd09(t *testing.T) {
	t.Log("P-BRD-09")
	orderSweep(t, func(r *orderRun) string {
		for i, got := range r.got {
			into := r.into[i+1]
			if got == "merged" && into != "main" || got == "elsewhere" && (into == "" || into == "main") {
				return "結果の語が、入った先と違う"
			}
		}
		return ""
	})
}

func TestLedgerPBrd10(t *testing.T) {
	t.Log("P-BRD-10")
	for code := 0; code < 4*4*2; code++ {
		waits, at, checks := code/8+1, code/2%4+1, []pulls.Checks{"failed", "running"}[code%2]
		if at > waits {
			continue
		}
		w := newFakeWorld()
		asked := w.theme("t", 1)
		w.github.pulls[1].Conflict = "unknown"
		w.onWait = func() {
			if w.waits == at {
				w.github.checks[fakeHead(1)] = checks
			}
			if w.waits == waits {
				w.github.pulls[1].Conflict = "none"
			}
		}
		if got := w.run(asked); !slices.Equal(got, []pulls.Result{"checks"}) || len(w.github.merges) != 0 {
			t.Fatalf("待ち %d 回の %d 回目に %s: 結果 %v・命令 %v", waits, at, checks, got, w.github.merges)
		}
	}
}
