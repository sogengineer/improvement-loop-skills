//go:build unix

//declscope:namespace pulled

// WHY: wrap の中の替え玉で git と PR の口を作り直すと、本番の push と PR の聞き方の壊れを見逃す
package scenario

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/outcomefile"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/worktree"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/scenario/script"
)

const pulledApartText = "別々に進んだ"

type pulledStory struct {
	t       *testing.T
	w       *world
	o       shape.Order
	branch  string
	pulls   wrap.PublishPort
	wait    func()
	entries []domain.Entry
	now     domain.Instant
	token   int64
	files   int
}

func pulledNew(t *testing.T) *pulledStory {
	t.Helper()
	// WHY: 本番の git の口は試験のプロセスの環境を読む。実行者の設定が混ざると取り込みの結果が変わる
	for key, value := range map[string]string{"HOME": t.TempDir(), "GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.com", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.com"} {
		t.Setenv(key, value)
	}
	w := worldBuild(t)
	s := &pulledStory{t: t, w: w, o: shape.Order{Round: 1, Lane: "r1/t", Token: 4, Step: domain.StepPublish, Theme: "t", Attempt: 1,
		Cwd: filepath.Join(w.root, "wt"), ResultPath: filepath.Join(w.root, "result.json")}}
	s.branch = wrap.ThemeBranch(s.o)
	if err := worktree.NewWorktree(w.project, "main").Prepare(context.Background(), s.o.Cwd, s.branch); err != nil {
		t.Fatal(err)
	}
	s.pulls = w.publisher(s.o.Cwd)
	return s
}

func (s *pulledStory) git(dir string, args ...string) string {
	s.t.Helper()
	return s.w.git(dir, args...)
}

func (s *pulledStory) commit(dir string) string {
	s.t.Helper()
	s.files++
	name := fmt.Sprintf("f%d.txt", s.files)
	if err := os.WriteFile(filepath.Join(dir, name), []byte(name+"\n"), 0o600); err != nil {
		s.t.Fatal(err)
	}
	s.git(dir, "add", ".")
	s.git(dir, "commit", "-q", "-m", name)
	return s.git(dir, "rev-parse", "HEAD")
}

func (s *pulledStory) local() string { return s.git(s.o.Cwd, "rev-parse", "HEAD") }

func (s *pulledStory) remote() string {
	head, _, _ := strings.Cut(s.git(s.o.Cwd, "ls-remote", s.w.origin, "refs/heads/"+s.branch), "\t")
	return head
}

func (s *pulledStory) has(tip, commit string) bool {
	s.t.Helper()
	return slices.Contains(s.revs(tip), commit)
}

func (s *pulledStory) revs(args ...string) []string {
	s.t.Helper()
	return strings.Fields(s.git(s.w.origin, append([]string{"rev-list"}, args...)...))
}

func (s *pulledStory) stamp() domain.Stamp {
	s.token++
	return domain.NewStamp(1, 1, "r1/t", s.token)
}

func (s *pulledStory) judged(stamp domain.Stamp, step domain.StepID, gate domain.GateDecision, raw string) {
	s.t.Helper()
	e, err := domain.NewJudgedEntry(stamp, domain.NewRun(step, domain.NewTarget("t", ""), 1), gate, false, raw)
	if err != nil {
		s.t.Fatal(err)
	}
	s.entries = append(s.entries, e)
}

func (s *pulledStory) check() {
	s.t.Helper()
	stamp := s.stamp()
	s.entries = append(s.entries, domain.NewCheckRanEntry(stamp, "G1", s.git(s.o.Cwd, "rev-parse", "HEAD^{tree}"), true, 1, ""))
	s.judged(stamp, domain.StepCheck, domain.GatePass, "{}")
}

func (s *pulledStory) run() *result.Publish {
	s.t.Helper()
	err := wrap.Run(context.Background(), wrap.Deps{Worktree: worktree.NewWorktree(s.w.project, "main"), Publisher: s.pulls,
		Outcomes: outcomefile.NewWriter(), MainRef: "main", FreeSlot: func() {},
		Entries:     func() ([]domain.Entry, error) { return s.entries, nil },
		RenderBrief: func(domain.StepID, wrap.BriefInputs) (string, error) { return "本文", nil },
		Now:         func() domain.Instant { return s.now },
		Wait: func(_ context.Context, d domain.Span) error {
			s.now += domain.Instant(d)
			if s.wait != nil {
				s.wait()
			}
			return nil
		}}, s.o)
	if err != nil {
		s.t.Fatal(err)
	}
	out, _, err := outcomefile.NewReader().Read(s.o.ResultPath)
	if err != nil {
		s.t.Fatal(err)
	}
	return out.Result.Publish
}

// WHY: 本物の通過判定と違う判定を記録すると、公開済みの先頭の読み違いをこの試験が見逃す
func (s *pulledStory) publish() *result.Publish {
	s.t.Helper()
	p := s.run()
	raw, err := json.Marshal(result.Step{Publish: p})
	if err != nil {
		s.t.Fatal(err)
	}
	gate := domain.GatePass
	switch {
	case p.Refused != "":
		gate = domain.GateRedo
	case p.State != "merged" && p.Head != s.remote():
		gate = domain.GateBack
	}
	s.judged(s.stamp(), domain.StepPublish, gate, string(raw))
	return p
}

func (s *pulledStory) checked() *result.Publish {
	s.t.Helper()
	s.check()
	p := s.publish()
	if p.Refused == "" && p.State != "merged" && p.Head != s.remote() {
		s.check()
		p = s.publish()
	}
	return p
}

func (s *pulledStory) pushed() (a, b string) {
	s.t.Helper()
	a = s.commit(s.o.Cwd)
	b = s.commit(s.o.Cwd)
	if p := s.checked(); p.Refused != "" || s.remote() != b {
		s.t.Fatalf("最初の公開: %+v", p)
	}
	return a, b
}

func (s *pulledStory) human(from string) string {
	s.t.Helper()
	dir := filepath.Join(s.t.TempDir(), "human")
	s.git(s.w.project, "clone", "-q", "-b", s.branch, s.w.origin, dir)
	if from != "" {
		s.git(dir, "reset", "-q", "--hard", from)
	}
	return dir
}

func (s *pulledStory) push(dir string) { s.git(dir, "push", "-q", "-f", "origin", s.branch) }

func (s *pulledStory) humanAdds() string {
	s.t.Helper()
	dir := s.human("")
	h := s.commit(dir)
	s.push(dir)
	return h
}

func (s *pulledStory) mainMoves() {
	s.t.Helper()
	s.commit(s.w.project)
	s.git(s.w.project, "push", "-q", "origin", "main")
}

func (s *pulledStory) align() {
	s.t.Helper()
	s.git(s.o.Cwd, "fetch", "-q", "origin", s.branch)
	s.git(s.o.Cwd, "reset", "-q", "--hard", "FETCH_HEAD")
}

func (s *pulledStory) merge() {
	s.t.Helper()
	g, err := script.LoadGitHub(s.w.script.Scratch)
	if err != nil {
		s.t.Fatal(err)
	}
	for i := range g.PullRequests {
		g.PullRequests[i].State = "MERGED"
	}
	if err := script.SaveGitHub(s.w.script.Scratch, g); err != nil {
		s.t.Fatal(err)
	}
}

func (s *pulledStory) refused(p *result.Publish, remote string) {
	s.t.Helper()
	if !strings.Contains(p.Refused, pulledApartText) || !strings.Contains(p.Refused, s.branch) || !strings.Contains(p.Refused, "「もう一度」") {
		s.t.Fatalf("断らない: %+v", p)
	}
	if s.remote() != remote {
		s.t.Fatalf("origin が動いた: %s（%s のまま）", s.remote(), remote)
	}
}

func (s *pulledStory) rewrites(a string) (c string) {
	s.t.Helper()
	dir := s.human(a)
	c = s.commit(dir)
	s.push(dir)
	return c
}

func (s *pulledStory) removes(a string) string {
	s.t.Helper()
	s.push(s.human(a))
	return a
}

func TestAPullRewrittenByAPersonIsNotPushedBackUntilTheLocalBranchIsAligned(t *testing.T) {
	for name, rewrite := range map[string]func(*pulledStory, string) string{"A から C へ書き換え": (*pulledStory).rewrites, "B を消して A に戻す": (*pulledStory).removes} {
		for after, then := range map[string]func(*pulledStory){
			"そのまま合わせる":    func(*pulledStory) {},
			"main も進んでいる": (*pulledStory).mainMoves,
			"合わせた後に直しを足す": func(s *pulledStory) { s.commit(s.o.Cwd) },
		} {
			t.Run(name+"・"+after, func(t *testing.T) {
				s := pulledNew(t)
				a, b := s.pushed()
				h := rewrite(s, a)
				s.refused(s.checked(), h)
				s.refused(s.checked(), h)
				s.align()
				then(s)
				if p := s.checked(); p.Refused != "" || s.remote() != s.local() || !s.has(s.remote(), h) || s.has(s.remote(), b) {
					t.Fatalf("合わせた後に進まない: %+v（PR %s・手元 %s）", p, s.remote(), s.local())
				}
			})
		}
	}
}

func TestAPersonsCommitBesideAnUnpublishedFixIsRefusedAndBothAreKept(t *testing.T) {
	for name, main := range map[string]bool{"直しだけ": false, "直しと main の取り込み": true} {
		t.Run(name, func(t *testing.T) {
			s := pulledNew(t)
			s.pushed()
			if main {
				s.mainMoves()
				s.check()
				s.publish()
			}
			f := s.commit(s.o.Cwd)
			h := s.humanAdds()
			s.refused(s.checked(), h)
			s.git(s.o.Cwd, "merge-base", "--is-ancestor", f, "HEAD")
		})
	}
}

func TestAPersonsCommitIsTakenInBesideOnlyAMainMerge(t *testing.T) {
	s := pulledNew(t)
	s.pushed()
	s.mainMoves()
	s.check()
	if p := s.publish(); p.Refused != "" {
		t.Fatalf("検査へ戻らない: %+v", p)
	}
	m := s.local()
	h := s.humanAdds()
	s.check()
	if p := s.publish(); p.Refused != "" {
		t.Fatalf("取り込まない: %+v", p)
	}
	if p := s.checked(); p.Refused != "" || !s.has(s.remote(), h) || !s.has(s.remote(), m) {
		t.Fatalf("押し上がらない: %+v", p)
	}
}

func TestOnlyAnUnpublishedFixOrAMovedTreeIsPushed(t *testing.T) {
	for name, then := range map[string]func(*pulledStory){
		"公開前の直し": func(s *pulledStory) { s.commit(s.o.Cwd) },
		"木が変わって検査へ戻っただけ": func(s *pulledStory) {
			s.mainMoves()
			s.check()
			s.publish()
		},
		"戻った後に直し": func(s *pulledStory) {
			s.mainMoves()
			s.check()
			s.publish()
			s.commit(s.o.Cwd)
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := pulledNew(t)
			s.pushed()
			then(s)
			if p := s.checked(); p.Refused != "" || s.remote() != s.local() {
				t.Fatalf("押し上がらない: %+v", p)
			}
		})
	}
}

func TestNothingAPersonRemovedReturnsAndNothingAPersonAddedIsLost(t *testing.T) {
	// WHY: 1回が git を何十回も起こすので、既定の100回のままだとこの試験だけで3分近くかかる
	checks := flag.Lookup("rapid.checks").Value.String()
	t.Cleanup(func() {
		if err := flag.Set("rapid.checks", checks); err != nil {
			t.Error(err)
		}
	})
	if err := flag.Set("rapid.checks", "20"); err != nil {
		t.Fatal(err)
	}
	rapid.Check(t, func(rt *rapid.T) {
		s := pulledNew(t)
		s.pushed()
		var added, removed []string
		loopPushed := s.remote()
		ops := []string{"直し", "main", "足す", "書き換え", "公開", "手元合わせ"}
		for _, op := range rapid.SliceOfN(rapid.SampledFrom(ops), 2, 7).Draw(rt, "並び") {
			switch op {
			case "直し":
				s.commit(s.o.Cwd)
			case "main":
				s.mainMoves()
			case "足す":
				added = append(added, s.humanAdds())
			case "書き換え":
				old := s.revs(s.remote(), "^main")
				s.git(s.o.Cwd, "fetch", "-q", "origin", s.branch)
				// WHY: 取り込んで押し上げる前に人が消したコミットは今の決まりでは戻るので、その書き換えは外す
				held := strings.Fields(s.git(s.o.Cwd, "rev-list", "HEAD", "^"+loopPushed, "^main"))
				if slices.ContainsFunc(held, func(c string) bool { return slices.Contains(old, c) }) || len(old) < 2 {
					continue
				}
				dir := s.human(old[rapid.IntRange(1, len(old)-1).Draw(rt, "戻す先")])
				if rapid.Bool().Draw(rt, "足してから押し上げる") {
					added = append(added, s.commit(dir))
				}
				s.push(dir)
				for _, c := range old {
					if !s.has(s.remote(), c) {
						removed = append(removed, c)
					}
				}
				added = slices.DeleteFunc(added, func(c string) bool { return slices.Contains(removed, c) })
			case "公開":
				if p := s.checked(); p.Refused == "" {
					loopPushed = s.remote()
				}
			case "手元合わせ":
				s.align()
			}
			for _, c := range removed {
				if s.has(s.remote(), c) {
					rt.Fatalf("人が消した %s が戻った", c)
				}
			}
			for _, c := range added {
				if !s.has(s.remote(), c) {
					rt.Fatalf("人が足した %s が消えた", c)
				}
			}
		}
	})
}

func TestARewrittenPullThatWasMergedCloses(t *testing.T) {
	for name, rewrite := range map[string]func(*pulledStory, string) string{"書き換え": (*pulledStory).rewrites, "消した": (*pulledStory).removes} {
		t.Run(name, func(t *testing.T) {
			s := pulledNew(t)
			a, _ := s.pushed()
			h := rewrite(s, a)
			s.merge()
			if p := s.checked(); p.Refused != "" || p.State != "merged" || s.remote() != h {
				t.Fatalf("閉じない: %+v", p)
			}
		})
	}
}

func TestACommitAddedToThePullDuringTheCIWaitIsTakenInByTheNextAttempt(t *testing.T) {
	s := pulledNew(t)
	s.commit(s.o.Cwd)
	var added string
	s.wait = func() {
		if added == "" {
			added = s.humanAdds()
		}
	}

	s.check()
	if p := s.run(); added == "" || p.Refused == "" {
		t.Fatalf("足されたコミットがあるのに通した: %+v", p)
	}
	if p := s.run(); p.Refused != "" || p.Head != added || s.w.lastCIAsk() == "" || s.w.lastCIAsk() == added {
		t.Fatalf("取り込んで検査へ戻さない: %+v（足した %s・聞いた %s）", p, added, s.w.lastCIAsk())
	}
	s.check()
	for range [2]int{} {
		if p := s.run(); p.Refused != "" || p.Head != added || s.remote() != added || s.w.lastCIAsk() != added {
			t.Fatalf("足されたコミットの CI で閉じない: %+v", p)
		}
	}
	s.git(s.w.project, "push", "-q", "origin", "--delete", s.branch)
	s.merge()
	if p := s.run(); p.Refused != "" || p.State != "merged" || p.Head != added {
		t.Fatalf("マージされてブランチが消えた後: %+v", p)
	}
}
