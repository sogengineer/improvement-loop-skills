//go:build unix

//declscope:namespace world

package scenario

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/recordfile"
	"github.com/sogengineer/improvement-loop-skills/internal/scenario/script"
)

//declscope:shared
func (w *world) entries() []domain.Entry {
	raw, err := os.ReadFile(w.sys.recordPath(w))
	if err != nil {
		return nil
	}
	var out []domain.Entry
	for _, line := range strings.Split(string(raw), "\n") {
		if e, err := recordfile.DecodeLine([]byte(line)); err == nil && e != nil {
			out = append(out, *e)
		}
	}
	return out
}

//declscope:shared
func (w *world) count(kind domain.EntryKind, match func(domain.Entry) bool) int {
	n := 0
	for _, e := range w.entries() {
		if e.Kind() == kind && (match == nil || match(e)) {
			n++
		}
	}
	return n
}

//declscope:shared
func (w *world) laneState(lane string) string {
	return w.sys.lanes(w)[lane]
}

//declscope:shared
func (w *world) escalation(lane string) domain.EscalationCause {
	var cause domain.EscalationCause
	for _, e := range w.entries() {
		if e.Kind() == domain.EscalatedKind && e.Lane() == lane {
			cause = e.Cause()
		}
	}
	return cause
}

//declscope:shared
func (w *world) passed(lane string, step domain.StepID) *result.Step {
	var out *result.Step
	for _, e := range w.entries() {
		if e.Kind() == domain.RunEnded && e.Lane() == lane && e.Run().Step() == step && e.Decision() == domain.GatePass {
			var r result.Step
			if json.Unmarshal([]byte(e.StepResult()), &r) == nil {
				out = &r
			}
		}
	}
	return out
}

//declscope:shared
func (w *world) pullRequests() []script.PullRequest {
	g, err := script.LoadGitHub(w.scratch)
	if err != nil {
		w.t.Fatal(err)
	}
	return g.PullRequests
}

//declscope:shared
func (w *world) starts() []script.Start {
	raw, _ := os.ReadFile(filepath.Join(w.scratch, script.StartsFile)) // WHY: 無ければまだ誰も起きていない
	var out []script.Start
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var s script.Start
		if json.Unmarshal([]byte(line), &s) == nil {
			out = append(out, s)
		}
	}
	return out
}

//declscope:shared
func (w *world) briefs(step domain.StepID) []string {
	var out []string
	for _, s := range w.starts() {
		if s.Step == string(step) {
			out = append(out, s.Brief)
		}
	}
	return out
}

//declscope:shared
func (w *world) lastCIAsk() string {
	raw, _ := os.ReadFile(filepath.Join(w.scratch, script.CIAsksFile)) // WHY: 無ければまだ聞いていない
	asks := strings.Fields(string(raw))
	if len(asks) == 0 {
		return ""
	}
	return strings.Trim(asks[len(asks)-1], `"`)
}

//declscope:shared
func (w *world) lines(name string) int {
	raw, _ := os.ReadFile(filepath.Join(w.scratch, name)) // WHY: 無ければ0行
	return strings.Count(string(raw), "\n")
}

func (w *world) groups() []domain.Group {
	var out []domain.Group
	for _, e := range w.entries() {
		if e.Kind() == domain.Spawned && e.Group().Pgid() > 0 {
			out = append(out, e.Group())
		}
	}
	return out
}

//declscope:shared
func (w *world) liveAgents() []int {
	entries, _ := os.ReadDir(filepath.Join(w.scratch, script.ActiveDir)) // WHY: 無ければまだ誰も起きていない
	var out []int
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err == nil && syscall.Kill(pid, 0) == nil {
			out = append(out, pid)
		}
	}
	return out
}

//declscope:shared
func (w *world) onePullRequest() {
	w.t.Helper()
	prs := w.pullRequests()
	if len(prs) != 1 || prs[0].Head != w.branch || !prs[0].Draft {
		w.t.Fatalf("PR が1本の draft でない: %+v", prs)
	}
	heads := strings.Fields(w.git(w.origin, "for-each-ref", "--format=%(refname:short)", "refs/heads/feature"))
	if len(heads) != 1 || heads[0] != w.branch {
		w.t.Fatalf("origin の作業ブランチが1つでない: %v", heads)
	}
}

//declscope:shared
func (w *world) noQuestion() {
	w.t.Helper()
	if n := w.count(domain.RunEnded, func(e domain.Entry) bool { return e.Outcome() == domain.Asked }); n != 0 {
		w.t.Fatalf("人への問いが %d 回立った", n)
	}
}
