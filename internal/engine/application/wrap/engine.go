//declscope:core

package wrap

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: この文と CIRefusal の頭で記録の行を読み分ける。変えると、記録済みの行が出し口の断りに読まれる
const ConflictRefusal = "main の取り込みで衝突した: "

const CIRefusal = "CI が落ちた: "

const ciUnfinished = "CI が終わらない: "

const movedRefusal = "PR に、ループの出していないコミットが足された。次の試行で取り込んで、検査からやり直す"

// WHY: ciSettle は遅れて出る検査を待つ間。押し上げてからこれがたつまで合格で閉じない
const (
	ciEvery    = domain.Minute / 2
	ciSettle   = 2 * domain.Minute
	ciLimit    = 40 * domain.Minute
	ciLogLimit = 2
)

// WHY: 断りの字は記録の行を読み分けるので日本語のまま残し、人に見せる理由だけを組にする
func RefusalText(refused string) message.Text {
	if refused == movedRefusal {
		return message.Rendered(refused, "A commit the loop didn't make was added to the PR. The next attempt takes it in and starts again from checks.")
	}
	if rest, ok := strings.CutPrefix(refused, ciUnfinished); ok {
		return message.Rendered(refused, "CI didn't finish: "+rest)
	}
	return message.Rendered(refused, refused)
}

const (
	stateDraft  = "draft"
	stateOpen   = "open"
	stateMerged = "merged"
	stateClosed = "closed"
)

func (w *work) engineWork(ctx context.Context) error {
	switch w.o.Step {
	case domain.StepCheck:
		return w.runChecks(ctx)
	case domain.StepPublish:
		return w.publish(ctx)
	}
	return message.Errorf("エンジンのステップ %q の手順が無い", "There is no procedure for the engine step %q", w.o.Step)
}

// WHY: 落ちた組があっても後の組を回す。止めると、直しに渡す失敗の要約が欠ける
func (w *work) runChecks(ctx context.Context) error {
	tree, err := w.d.Worktree.Tree(w.o.Cwd)
	if err != nil {
		return message.Errorf("木のハッシュを読めない: %w", "Cannot read the tree hash: %w", err)
	}
	planned, fullRunReason, err := w.d.Checks.Plan(ctx, w.o.Cwd)
	if err != nil {
		return message.Errorf("検査を選べない: %w", "Cannot choose the checks: %w", err)
	}
	var failed []string
	for _, name := range planned {
		if passed, failure := w.runNamed(ctx, w.o.Cwd, shape.CheckResult{Check: name, Tree: tree, FullRunReason: fullRunReason}); !passed {
			failed = append(failed, failureLine(w.d.Language, name, failure))
		}
	}
	w.out.Result = &result.Step{Check: &result.Check{Tree: tree, Passed: len(failed) == 0, Failures: strings.Join(failed, "\n")}}
	return nil
}

func failureLine(l message.Language, name string, err error) string {
	if err != nil {
		return name + ": " + message.FromError(err).In(l)
	}
	return message.New("%s: 落ちた", "%s: failed", name).In(l)
}

func listJoin(l message.Language) string { return message.New("・", ", ").In(l) }

func passedChecks(entries []domain.Entry, tree string) map[string]bool {
	out := map[string]bool{}
	for _, e := range entries {
		if e.Kind() == domain.CheckRan && e.Tree() == tree && e.Passed() {
			out[e.Check()] = true
		}
	}
	return out
}

// WHY: マージ済み・閉じた PR は衝突より先に見る。後にすると、終わった PR に衝突の直しが起きる
func (w *work) publish(ctx context.Context) error {
	pub := &result.Publish{}
	w.out.Result = &result.Step{Publish: pub}
	number, state, _, err := w.d.Publisher.Pull(ctx, w.branch)
	if err != nil {
		return message.Errorf("PR の有無を聞けない: %w", "Cannot ask whether there is a PR: %w", err)
	}
	pub.Number, pub.State = number, state
	ended := state == stateMerged || state == stateClosed
	moved, err := w.treeMoved()
	if err != nil {
		return err
	}
	switch {
	case ended:
	case w.apart:
		pub.Refused = message.New("PR のブランチが、ループの手元と別々に進んだ（人が履歴を書き換えたか、公開前の直しがある間にコミットが足された）。手元のブランチ %s を PR に合わせてから「もう一度」を選ぶか、この PR を人が引き取る",
			"The PR branch and the local branch of the loop have diverged (someone rewrote the history, or commits were added while an unpublished fix existed). Match the local branch %s to the PR and choose Retry, or take over this PR yourself", w.branch).In(w.d.Language)
	case len(w.conflicts) > 0:
		pub.Refused = ConflictRefusal + strings.Join(w.conflicts, listJoin(w.d.Language))
	case !moved:
		passed, err := w.prePublish(ctx, pub)
		if err != nil {
			return err
		}
		if passed {
			return w.pushAndWait(ctx, pub)
		}
	}
	return w.finishPublish(pub)
}

func (w *work) pushAndWait(ctx context.Context, pub *result.Publish) (err error) {
	if err := w.push(ctx, pub); err != nil {
		return err
	}
	w.d.FreeSlot() // WHY: 持ったまま CI を待つと、その間ほかのレーンの検査が1つも始まらない
	pushed := pub.Refused == ""
	if pushed {
		if pub.Refused, err = w.awaitCI(ctx); err != nil {
			return message.Errorf("CI を待てない: %w", "Cannot wait for CI: %w", err)
		}
	}
	// WHY: 断られた後も聞き直す（押し上げる前に人がマージか閉じた PR は、通して閉じる）
	var head string
	if pub.Number, pub.State, head, err = w.d.Publisher.Pull(ctx, w.branch); err != nil {
		return message.Errorf("公開の後の PR を聞けない: %w", "Cannot ask about the PR after publishing: %w", err)
	}
	if err := w.finishPublish(pub); err != nil {
		return err
	}
	// WHY: 前の先頭の合格では閉じない。足されたコミットは次の試行の用意が取り込む
	if pushed && (pub.State == stateDraft || pub.State == stateOpen) && head != pub.Head {
		pub.Refused = movedRefusal
	}
	return nil
}

func (w *work) treeMoved() (bool, error) {
	tree, err := w.d.Worktree.Tree(w.o.Cwd)
	if err != nil {
		return false, message.Errorf("木のハッシュを読めない: %w", "Cannot read the tree hash: %w", err)
	}
	checked := lastCheckedTree(w.entries, w.o.Lane, domain.ThemeOf(w.o.Lane))
	return checked == "" || tree != checked, nil
}

func lastCheckedTree(entries []domain.Entry, lanes ...string) string {
	trees := map[string]string{}
	checked := ""
	for _, e := range entries {
		if !slices.Contains(lanes, e.Lane()) {
			continue
		}
		key := e.Lane() + "#" + strconv.FormatInt(e.Token(), 10)
		switch {
		case e.Kind() == domain.CheckRan:
			trees[key] = e.Tree()
		case e.Kind() == domain.RunEnded && e.Run().Step() == domain.StepCheck && e.Decision() == domain.GatePass:
			checked = trees[key]
		}
	}
	return checked
}

func (w *work) push(ctx context.Context, pub *result.Publish) error {
	in := BriefInputs{Order: w.o, Entries: w.entries}
	if !w.d.Guarded {
		in.GuardNote = guardNote(w.d.Language, w.entries, w.o.Lane)
	}
	body, err := w.d.RenderBrief(domain.StepPublish, in)
	if err != nil {
		return message.Errorf("PR の本文を組めない: %w", "Cannot build the PR description: %w", err)
	}
	if _, err := w.d.Publisher.Publish(ctx, w.branch, fmt.Sprintf("%.256s", w.o.Theme), body, pub.Number != 0); err != nil {
		var refused *RefusedError
		if errors.As(err, &refused) {
			pub.Refused = refused.Text
			return nil
		}
		return message.Errorf("PR を公開できない: %w", "Cannot publish the PR: %w", err)
	}
	return nil
}

// WHY: 前の先頭の合格を読み違えないよう、押し上げた先頭のコミットの CI だけを待つ。戻り値は断りの文
func (w *work) awaitCI(ctx context.Context) (string, error) {
	head, err := w.d.Worktree.Head(w.o.Cwd)
	if err != nil {
		return "", message.Errorf("先頭を読めない: %w", "Cannot read the head: %w", err)
	}
	// WHY: 直し0コミットで同じ先頭の落ちはコードのせいでない。回し直さないと同じ落ちで直しへ戻り続ける
	before := lastPushed(w.entries, w.o.Lane)
	rerun := before.Head == head && strings.HasPrefix(before.Refused, CIRefusal)
	asked := map[int64]bool{}
	started := w.d.Now()
	for {
		ci, err := w.d.Publisher.CI(ctx, head)
		waited := domain.Span(w.d.Now() - started)
		failed, pending := ci.Outcome()
		if err == nil && rerun && !pending {
			rerun = false
			w.rerunFailed(ctx, ci.Runs, asked)
		}
		// WHY: 頼んだ直後は前の attempt の落ちが読めるので、attempt が進むまで待ちに数える
		pending = pending || slices.ContainsFunc(ci.Runs, func(r shape.CIRun) bool { return asked[r.ID] && r.Attempt == 1 })
		switch {
		case err != nil:
			if waited >= ciLimit {
				return "", err
			}
		case len(failed) > 0 && (!pending || waited >= ciLimit):
			return w.ciFailure(ctx, failed), nil
		case !pending && waited >= ciSettle:
			return "", nil
		case waited >= ciLimit:
			return ciUnfinished + message.New("%d 分待っても終わらない検査がある", "some checks have not finished after %d minutes", ciLimit/domain.Minute).In(w.d.Language), nil
		}
		if err := w.d.Wait(ctx, ciEvery); err != nil {
			return "", err
		}
	}
}

// WHY: attempt が2以上なら回し直し済み
func (w *work) rerunFailed(ctx context.Context, runs []shape.CIRun, asked map[int64]bool) {
	for _, r := range runs {
		if r.Failed && r.Attempt == 1 && w.d.Publisher.Rerun(ctx, r.ID) == nil {
			asked[r.ID] = true
		}
	}
}

func (w *work) ciFailure(ctx context.Context, failed []shape.CICheck) string {
	var names, logs []string
	for _, c := range failed {
		names = append(names, c.Name)
		if c.Job == 0 || len(logs) >= ciLogLimit {
			continue
		}
		log, err := w.d.Publisher.FailedLog(ctx, c.Job)
		if err != nil {
			log = message.New("落ちたログを読めない: %s", "Cannot read the failed log: %s", err).In(w.d.Language)
		}
		logs = append(logs, "["+c.Name+"]\n"+log)
	}
	return CIRefusal + strings.Join(append([]string{strings.Join(names, listJoin(w.d.Language))}, logs...), "\n")
}

func (w *work) finishPublish(pub *result.Publish) error {
	head, err := w.d.Worktree.Head(w.o.Cwd)
	if err != nil {
		return message.Errorf("先頭を読めない: %w", "Cannot read the head: %w", err)
	}
	tree, err := w.d.Worktree.Tree(w.o.Cwd)
	if err != nil {
		return message.Errorf("木のハッシュを読めない: %w", "Cannot read the tree hash: %w", err)
	}
	pub.Head, pub.MainHead, pub.Tree = head, w.mainHead, tree
	return nil
}

// WHY: 押し上げていない公開（検査へ戻した・衝突・検査の落ち・断り）を数えると、触っていない PR を断る
func lastPushed(entries []domain.Entry, lane string) (last result.Publish) {
	for _, e := range entries {
		if res, _ := result.Decode(e.StepResult()); res != nil && res.Publish != nil && domain.ThemeOf(e.Lane()) == domain.ThemeOf(lane) {
			p := res.Publish
			if e.Decision() == domain.GatePass && (p.State == stateDraft || p.State == stateOpen) || p.Refused == movedRefusal || strings.HasPrefix(p.Refused, CIRefusal) || strings.HasPrefix(p.Refused, ciUnfinished) {
				last = *p
			}
		}
	}
	return last
}
