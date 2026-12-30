//declscope:core

// WHY: 外への操作は、する前に済んでいるかを聞く。聞かないと、落ちて起こし直したとき2回行う
package wrap

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/wrap/shape"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/progress"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/domain/step"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type BriefInputs struct {
	Order     shape.Order
	Entries   []domain.Entry
	Conflicts []string
	GuardNote string
	Refused   shape.Outcome
	FormalDir string
}

// WHY: 形式検証の文も PR の本文に載るので、本文と同じ見分け方にする
func LocalPatterns() (paths, hashes *regexp.Regexp) { return bodyPaths, bodyHex }

type Deps struct {
	Worktree    WorktreePort
	Publisher   PublishPort
	Checks      CheckPort
	Agent       AgentPort
	Outcomes    OutcomePort
	CheckReply  func(id domain.StepID, text string) (*result.Step, []string)
	RenderBrief func(id domain.StepID, in BriefInputs) (string, error)
	Entries     func() ([]domain.Entry, error)
	ReadOutcome func(path string) (shape.Outcome, domain.Instant, error)
	Figures     func(round int, entries []domain.Entry) (string, error)
	Declared    func(entries []domain.Entry, round int, theme, slice string) []string
	Document    func(path string) (string, error)
	MainRef     string
	PrePublish  string
	Baseline    string
	Prepare     string
	Guarded     bool
	Now         func() domain.Instant
	Wait        func(context.Context, domain.Span) error
	FreeSlot    func()
	MinFree     int64
	Language    message.Language
	// WHY: 形式検証をしないループでは nil。返答の形は3通りで、どれを使うかは確かめた結果で決まる
	Formal                    FormalPort
	CheckFormal, CheckSkipped func(id domain.StepID, text string) (*result.Step, []string)
}

func Run(ctx context.Context, d Deps, o shape.Order) error {
	rows := step.Table()
	at := slices.IndexFunc(rows, func(r step.Row) bool { return r.ID() == o.Step })
	if at < 0 {
		return message.Errorf("知らないステップ %q", "Unknown step %q", o.Step)
	}
	row := rows[at]
	entries, err := d.Entries()
	if err != nil {
		return message.Errorf("記録を読めない: %w", "Cannot read the record: %w", err)
	}
	ws := &work{d: d, o: o, entries: entries, out: shape.Outcome{Lane: o.Lane, Token: o.Token, Step: o.Step, Model: o.Model, Reason: domain.ReplyRecorded}}
	if !ws.lacksSpace(ctx, row) {
		if err := ws.perform(ctx, row); err != nil {
			return err
		}
	}
	if err := d.Outcomes.Write(o.ResultPath, ws.out); err != nil {
		return message.Errorf("結果のファイルを書けない: %w", "Cannot write the result file: %w", err)
	}
	return nil
}

func (w *work) perform(ctx context.Context, row step.Row) error {
	if err := w.prepare(ctx, row); err != nil {
		return err
	}
	if row.Actor() == step.ByEngine {
		w.out.Usage = domain.NewMissingUsage(domain.EngineStepUsage)
		return w.engineWork(ctx)
	}
	if passed, err := w.baseline(ctx); err != nil || !passed {
		return err
	}
	w.d.FreeSlot()
	return w.agentWork(ctx)
}

type work struct {
	d         Deps
	o         shape.Order
	entries   []domain.Entry
	out       shape.Outcome
	branch    string
	start     string
	since     string
	conflicts []string
	mainHead  string
	added     string
	apart     bool
	from      []string
	theme     string
}

// WHY: 準備のコマンドは毎回回す。新しい作業の場所には依存が無く、main の取り込みで依存も変わる
func (w *work) prepare(ctx context.Context, row step.Row) error {
	if row.Target() == step.PerRound {
		return nil
	}
	onSlice := row.Target() == step.PerSlice && w.o.Slice != ""
	w.branch = ThemeBranch(w.o)
	var from []string
	if onSlice {
		w.branch, w.theme, from = SliceBranch(w.o), w.branch, []string{w.branch}
	}
	if err := w.d.Worktree.Prepare(ctx, w.o.Cwd, w.branch, from...); err != nil {
		return message.Errorf("作業の場所を用意できない: %w", "Cannot prepare the workspace: %w", err)
	}
	var err error
	if row.ID() == domain.StepPublish {
		if err = w.fetchAdded(ctx); err != nil {
			return err
		}
	}
	if row.ID() == domain.StepImplement || row.ID() == domain.StepPublish {
		if w.mainHead, err = w.d.Worktree.Rev(w.o.Cwd, w.d.MainRef); err != nil {
			return message.Errorf("main の先頭を読めない: %w", "Cannot read the head of main: %w", err)
		}
		w.from = append(w.from, w.mainHead)
	}
	if w.conflicts, err = w.takeIn(ctx); err != nil {
		return err
	}
	if w.d.Prepare != "" {
		if passed, _, err := w.d.Checks.Run(ctx, w.o.Cwd, w.d.Prepare); err != nil || !passed {
			return message.Errorf("作業の場所の準備（%s）が通らない: %w", "The workspace preparation (%s) did not pass: %w", w.d.Prepare, notZeroExit(err))
		}
	}
	if w.start, err = w.d.Worktree.Head(w.o.Cwd); err != nil {
		return message.Errorf("始まりの先頭を読めない: %w", "Cannot read the starting head: %w", err)
	}
	if row.ID() == domain.StepImplement {
		if w.since, err = w.d.Worktree.KeepStart(w.o.Cwd, startName(w.entries, w.o.Lane), w.start); err != nil {
			return message.Errorf("コミットを数え始める所を残せない: %w", "Cannot keep the point to count commits from: %w", err)
		}
	}
	return nil
}

// WHY: errors.Join で足すと組の誤りが外れ、英語のループでも日本語の字になる
func notZeroExit(err error) error {
	if err == nil {
		return message.Errorf("終了コードが0でない", "the exit code is not 0")
	}
	return message.Errorf("%w\n終了コードが0でない", "%w\nthe exit code is not 0", err)
}

// WHY: 手元に残る、人が消した先頭や公開前の直しを混ぜて押し上げると、人の書き換えが戻る
func (w *work) fetchAdded(ctx context.Context) error {
	head, err := w.d.Worktree.Fetched(ctx, w.o.Cwd, w.branch)
	var ahead, own []string
	if err == nil && head != "" {
		ahead, err = w.d.Worktree.Ahead(ctx, w.o.Cwd, head)
		w.apart = slices.Contains(ahead, lastPushed(w.entries, w.o.Lane).Head)
		if err == nil && !w.apart && !w.d.Worktree.Contains(w.o.Cwd, head) {
			// WHY: マージも数えると、main を取り込んだだけの手元で人のコミットを断り続ける
			own, err = w.d.Worktree.Ahead(ctx, w.o.Cwd, head, w.d.MainRef, "--no-merges")
			w.apart = len(own) > 0
		}
		if !w.apart {
			w.added, w.from = head, append(w.from, head)
		}
	}
	if err != nil {
		return message.Errorf("PR に足されたコミットを取ってこられない: %w", "Cannot fetch the commits added to the PR: %w", err)
	}
	return nil
}

// WHY: 試行の先頭から数えると、返答を断られた試行のコミットを数え落とし、試行の上限に着く
func startName(entries []domain.Entry, lane string) string {
	turn, _ := turnOf(entries, lane)
	return fmt.Sprintf("%s-%d", LaneName(lane), turn)
}

// WHY: 通ったか戻された所で設計の回が替わる。問いと差し戻しでは、前の出力と答えを引き継ぐ
func turnOf(entries []domain.Entry, lane string) (token int64, after int) {
	for i, e := range entries {
		if e.Lane() == lane && e.Kind() == domain.RunEnded && (e.Decision() == domain.GatePass || e.Decision() == domain.GateBack) {
			token, after = e.Token(), i+1
		}
	}
	return token, after
}

// WHY: 用意と実装の後の確かめが同じ取り込みをする。後では、エージェントが衝突を解いて取り込んでいれば済んでいて何もせず、解いていなければ同じ衝突が返る（用意の時の衝突を写すと、解いた直しまで断る）
func (w *work) takeIn(ctx context.Context) (out []string, err error) {
	for _, from := range w.from {
		note := message.New("main を取り込んだ", "Merge main")
		if from == w.added {
			note = message.New("PR に足されたコミットを取り込んだ", "Merge the commits added to the PR")
		}
		conflicts, err := w.d.Worktree.MergeInto(ctx, w.o.Cwd, from, note.In(w.d.Language))
		if err != nil {
			return nil, message.Errorf("%s を取り込めない: %w", "Cannot merge %s: %w", from, err)
		}
		out = append(out, conflicts...)
	}
	if w.theme == "" {
		return out, nil
	}
	conflicts, err := w.d.Worktree.MergeApart(ctx, w.o.Cwd, w.theme, message.New("テーマのブランチを取り込んだ", "Merge the theme branch").In(w.d.Language))
	if err != nil {
		return nil, message.Errorf("%s を取り込めない: %w", "Cannot merge %s: %w", w.theme, err)
	}
	return append(out, conflicts...), nil
}

// WHY: 証拠の場所が空でないだけで受けると、無いファイルを指す「満たす」が通る
func (w *work) agentWork(ctx context.Context) error {
	formal := w.openFormal(ctx)
	brief, err := w.d.RenderBrief(w.o.Step, BriefInputs{Order: w.o, Entries: w.entries, Conflicts: w.conflicts, Refused: w.refused(), FormalDir: formal.run.Dir})
	if err != nil {
		return message.Errorf("依頼文を組めない: %w", "Cannot build the prompt: %w", err)
	}
	var reply string
	usage := w.out.Usage
	formal.watch(func() { reply, usage, err = w.d.Agent.Run(ctx, w.o.Model, w.o.Seat, w.o.Cwd, brief) })
	w.out.Usage = usage
	if err != nil {
		w.classify(err)
		return nil
	}
	if reply == "" {
		w.out.Reason = domain.NoReply
		return nil
	}
	res, problems := w.checkOf(formal)(w.o.Step, reply)
	problems = append(problems, w.judgeFormal(formal, res)...)
	unwritten, err := w.unwrittenFormalTests()
	if err != nil {
		return err
	}
	problems = append(problems, unwritten...)
	for i := 0; res != nil && res.Accept != nil && i < len(res.Accept.Criteria); i++ {
		if c := res.Accept.Criteria[i]; c.Verdict == "met" && !w.d.Worktree.Exists(w.o.Cwd, c.Evidence) {
			problems = append(problems, message.New("accept.criteria[%d].evidence の場所 %q に証拠が無い（保存した証拠のファイルの場所だけを書く）",
				"accept.criteria[%d].evidence points to %q, where there is no evidence (write only the path of the saved evidence file)", i, c.Evidence).In(w.d.Language))
		}
	}
	if res != nil && res.Accept != nil {
		problems = append(problems, w.pullBodyProblems(res.Accept)...)
	}
	if len(problems) == 0 && res != nil && res.Intake != nil {
		if problems, err = w.usedBranches(ctx, res.Intake); err != nil {
			return err
		}
	}
	if len(problems) > 0 || res == nil {
		w.out.Reason = domain.ReplyRefused
		w.out.Refusal, w.out.Reply = problems, reply
		return nil
	}
	w.out.Result = res
	return w.verify(ctx, res)
}

// WHY: 直前の終わりだけを見ると、断った後に上限の待ちや時間切れが挟まったとき、断られた返答が消える
func (w *work) refused() (out shape.Outcome) {
	for _, e := range w.entries {
		switch {
		case e.Lane() != w.o.Lane || e.Kind() != domain.RunEnded || e.NotStarted():
		case e.Decision() != "" || e.Run().Step() != w.o.Step:
			out = shape.Outcome{}
		case e.Reason() == domain.ReplyRefused:
			out, _, _ = w.d.ReadOutcome(StepFile(filepath.Dir(w.o.ResultPath), e.Lane(), e.Token(), ResultSuffix)) // WHY: 読めなければ空のまま。1つ前の返答を渡すと、断った理由と食い違う
		}
	}
	return out
}

// WHY: 前に使った名は、古いブランチに積み、マージ済みの PR を自分の物と読む。聞けなければ通さない
func (w *work) usedBranches(ctx context.Context, in *result.Intake) (out []string, err error) {
	for i, q := range in.Requests {
		if q.Verdict != "adopt" {
			continue
		}
		name := ThemeBranch(shape.Order{Branch: q.Branch})
		local, remote, err := w.d.Worktree.Taken(ctx, w.o.Cwd, name)
		if err != nil {
			return nil, message.Errorf("%s が使われているか確かめられない: %w", "Cannot check whether %s is in use: %w", name, err)
		}
		number, _, _, err := w.d.Publisher.Pull(ctx, name)
		if err != nil {
			return nil, message.Errorf("%s の PR を聞けない: %w", "Cannot ask about the PR of %s: %w", name, err)
		}
		for _, used := range []struct {
			is    bool
			where message.Text
		}{{local, message.New("手元のブランチ", "a local branch")}, {remote, message.New("origin のブランチ", "a branch on origin")}, {number > 0, message.New("PR #%d", "PR #%d", number)}} {
			if used.is {
				out = append(out, message.New("intake.requests[%d].branch %q は使われている（%s）。使っていない別の名にする",
					"intake.requests[%d].branch %q is already in use (%s). Choose a name that is not in use", i, q.Branch, used.where).In(w.d.Language))
			}
		}
	}
	return out, nil
}

func (w *work) classify(err error) {
	var limit *UsageLimitError
	var down *ProviderDownError
	var denied *DeniedError
	switch {
	case errors.As(err, &limit):
		w.out.Reason, w.out.WakeAt = domain.UsageLimit, limit.WakeAt
	case errors.As(err, &down):
		w.out.Reason, w.out.WakeAt = domain.ProviderDown, down.WakeAt
	case errors.As(err, &denied):
		w.out.Reason, w.out.Denied = domain.PermissionDenied, denied.Operations
	default:
		w.out.Reason = domain.NoReply
		// WHY: 理由を残さないと英語の人に失敗の原因が届かない。ja のループの記録は今のままにする
		if w.d.Language == message.English {
			w.out.Refusal = []string{message.FromError(err).In(message.English)}
		}
	}
}

// WHY: main を合わせた木との差で見ないと、取り込んだ main の変更が触ったファイルに混じる
func (w *work) verify(ctx context.Context, res *result.Step) error {
	if w.o.Step == domain.StepRetro && res.Retro != nil {
		where, err := w.d.Figures(w.o.Round, w.entries)
		if err != nil {
			return message.Errorf("数字の表を書けない: %w", "Cannot write the table of figures: %w", err)
		}
		res.Retro.Metrics = where
		return nil
	}
	if w.o.Step != domain.StepImplement || res.Implement == nil {
		return nil
	}
	impl := res.Implement
	var err error
	if impl.Conflicts, err = w.takeIn(ctx); err != nil {
		return err
	}
	if impl.Commits, err = w.d.Worktree.CommitsSince(ctx, w.o.Cwd, w.since, w.from...); err != nil {
		return message.Errorf("コミットを集められない: %w", "Cannot collect the commits: %w", err)
	}
	taken, err := w.d.Worktree.TakenIn(ctx, w.o.Cwd, w.since)
	if err != nil {
		return message.Errorf("取り込みのコミットを読めない: %w", "Cannot read the merge commits: %w", err)
	}
	impl.Commits = slices.DeleteFunc(impl.Commits, func(c string) bool { return slices.Contains(taken, c) })
	other, declared := w.since, w.o.Slice != "" && !progress.IsMainID(w.o.Slice)
	if declared {
		other = ThemeBranch(w.o)
	}
	base, err := w.d.Worktree.MergedTree(ctx, w.o.Cwd, other, w.mainHead)
	if err != nil {
		return message.Errorf("数え始めかテーマと、main を合わせた木を作れない: %w", "Cannot build the tree merging main with the starting point or the theme: %w", err)
	}
	if impl.Files, err = w.d.Worktree.ChangedSince(w.o.Cwd, base); err != nil {
		return message.Errorf("触ったファイルを集められない: %w", "Cannot collect the touched files: %w", err)
	}
	impl.Merged = len(impl.Conflicts) == 0
	if w.o.Slice != "" && impl.Merged {
		if err := w.joinSlice(ctx, impl, declared); err != nil {
			return err
		}
	}
	return w.guardFixes(ctx, impl)
}

// WHY: 取り込んでから断ると、次の試行では差に出ず、宣言の外の変更がテーマに残る
func (w *work) joinSlice(ctx context.Context, impl *result.Implement, declared bool) error {
	for _, file := range impl.Files {
		if declared && !step.Covers(w.d.Declared(w.entries, w.o.Round, w.o.Theme, w.o.Slice), file) {
			impl.Merged = false
			return nil
		}
	}
	theme, err := w.d.Worktree.Where(w.o.Cwd, ThemeBranch(w.o))
	if err != nil {
		return message.Errorf("テーマの作業の場所を探せない: %w", "Cannot find the workspace of the theme: %w", err)
	}
	note := message.New("スライス %s を取り込んだ", "Merge slice %s", w.o.Slice)
	if !declared {
		note = message.New("main の取り込みの直しを取り込んだ", "Merge the fixes made after merging main")
	}
	if impl.Conflicts, err = w.d.Worktree.MergeInto(ctx, theme, SliceBranch(w.o), note.In(w.d.Language)); err != nil {
		return message.Errorf("スライスをテーマのブランチへ取り込めない: %w", "Cannot merge the slice into the theme branch: %w", err)
	}
	impl.Merged = len(impl.Conflicts) == 0
	return nil
}
