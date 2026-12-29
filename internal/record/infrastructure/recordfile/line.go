package recordfile

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

// WHY: 行の形を変えたら上げる。上げないと、別の版の実行ファイルが行を読めない行として寄せる
const LineFormat = 2

type line struct {
	Format        int             `json:"format"`
	Kind          string          `json:"kind"`
	At            time.Time       `json:"at"`
	Round         int             `json:"round,omitempty"`
	Lane          string          `json:"lane,omitempty"`
	Token         int64           `json:"token,omitempty"`
	EngineVersion string          `json:"engine_version,omitempty"`
	ConfigDigest  string          `json:"config_digest,omitempty"`
	Rounds        int             `json:"rounds,omitempty"`
	Resume        bool            `json:"resume,omitempty"`
	Step          string          `json:"step,omitempty"`
	Theme         string          `json:"theme,omitempty"`
	Slice         string          `json:"slice,omitempty"`
	Attempt       int             `json:"attempt,omitempty"`
	LeaseUntil    *time.Time      `json:"lease_until,omitempty"`
	Model         string          `json:"model,omitempty"`
	Seat          string          `json:"seat,omitempty"`
	Cwd           string          `json:"cwd,omitempty"`
	Dirs          []string        `json:"dirs,omitempty"`
	Pgid          int             `json:"pgid,omitempty"`
	StartedAt     string          `json:"started_at,omitempty"`
	Outcome       string          `json:"outcome,omitempty"`
	Reason        string          `json:"reason,omitempty"`
	Decision      string          `json:"decision,omitempty"`
	Closes        bool            `json:"closes,omitempty"`
	StepResult    json.RawMessage `json:"result,omitempty"`
	Usage         *lineUsage      `json:"usage,omitempty"`
	UsageMissing  string          `json:"usage_missing,omitempty"`
	WakeAt        *time.Time      `json:"wake_at,omitempty"`
	Occupied      bool            `json:"occupied,omitempty"`
	Check         string          `json:"check,omitempty"`
	Tree          string          `json:"tree,omitempty"`
	Passed        *bool           `json:"passed,omitempty"`
	TookMS        int64           `json:"took_ms,omitempty"`
	FullRunReason string          `json:"full_run_reason,omitempty"`
	Answer        json.RawMessage `json:"answer,omitempty"`
	Cause         string          `json:"cause,omitempty"`
	Count         int             `json:"count,omitempty"`
	Instruction   string          `json:"instruction,omitempty"`
	Note          string          `json:"note,omitempty"`
}

type lineUsage struct {
	Input  int64 `json:"input"`
	Output int64 `json:"output"`
	Cache  int64 `json:"cache"`
}

func EncodeLine(e domain.Entry) ([]byte, error) {
	run := e.Run()
	l := line{
		Format: LineFormat, Kind: string(e.Kind()), At: lineClock(e.At()), Round: e.Round(), Lane: e.Lane(), Token: e.Token(),
		EngineVersion: e.EngineVersion(), ConfigDigest: e.ConfigDigest(), Rounds: e.Rounds(), Resume: e.Resume(),
		Step: string(run.Step()), Theme: run.Target().Theme(), Slice: run.Target().Slice(), Attempt: run.Attempt(),
		LeaseUntil: lineTime(e.LeaseUntil()), Model: e.Model(), Seat: e.Seat(), Cwd: e.Cwd(), Dirs: e.Dirs(),
		Pgid: e.Group().Pgid(), StartedAt: e.Group().StartedAt(),
		Outcome: string(e.Outcome()), Reason: string(e.Reason()), Decision: string(e.Decision()), Closes: e.Closes(),
		StepResult: json.RawMessage(e.StepResult()), WakeAt: lineTime(e.WakeAt()), Occupied: e.Occupied(),
		Check: e.Check(), Tree: e.Tree(), TookMS: int64(e.Took()), FullRunReason: e.FullRunReason(),
		Answer: json.RawMessage(e.Answer()), Cause: string(e.Cause()), Count: e.Count(), Instruction: string(e.Instruction()), Note: e.Note(),
	}
	switch e.Kind() {
	case domain.RunEnded:
		l.Usage, l.UsageMissing = lineUsageOf(e.Usage())
	case domain.CheckRan:
		passed := e.Passed()
		l.Passed = &passed
	}
	out, err := json.Marshal(l)
	if err != nil {
		return nil, message.Errorf("記録の行を作れない: %w", "cannot build a record line: %w", err)
	}
	return out, nil
}

func DecodeLine(raw []byte) (*domain.Entry, error) {
	var l line
	if err := json.Unmarshal(raw, &l); err != nil {
		return nil, message.Errorf("記録の行を読めない: %w", "cannot read a record line: %w", err)
	}
	if l.Format != LineFormat {
		return nil, message.Errorf("知らない形の版 %d", "unknown format version %d", l.Format)
	}
	at := lineInstant(l.At)
	stamp := domain.NewStamp(at, l.Round, l.Lane, l.Token)
	switch domain.EntryKind(l.Kind) {
	case domain.LoopStarted:
		return lineEntry(domain.NewLoopStartedEntry(at, l.EngineVersion, l.ConfigDigest, l.Rounds)), nil
	case domain.Booted:
		return lineEntry(domain.NewBootedEntry(at, l.Resume).WithEngineVersion(l.EngineVersion)), nil
	case domain.Issued:
		run, err := lineRun(l)
		if err != nil {
			return nil, err
		}
		return lineEntry(domain.NewIssuedEntry(stamp, *run, lineValue(l.LeaseUntil)).WithSeat(l.Model, l.Seat).WithPlace(l.Cwd, l.Dirs)), nil
	case domain.Spawned:
		return lineEntry(domain.NewSpawnedEntry(stamp, domain.NewGroup(l.Pgid, l.StartedAt))), nil
	case domain.RunEnded:
		return lineRunEnded(stamp, l)
	case domain.CheckRan:
		return lineEntry(domain.NewCheckRanEntry(stamp, l.Check, l.Tree, l.Passed != nil && *l.Passed, domain.Span(l.TookMS), l.FullRunReason)), nil
	case domain.Answered:
		return lineEntry(domain.NewAnsweredEntry(stamp, string(l.Answer))), nil
	case domain.EscalatedKind:
		return lineEntry(domain.NewEscalatedEntry(stamp, domain.EscalationCause(l.Cause), domain.Reason(l.Reason), l.Count).WithNote(l.Note)), nil
	case domain.InstructionKind:
		return lineEntry(domain.NewInstructionEntry(stamp, domain.Instruction(l.Instruction)).WithNote(l.Note)), nil
	case domain.Woke:
		return lineEntry(domain.NewWokeEntry(stamp)), nil
	case domain.Steered:
		return lineEntry(domain.NewSteeredEntry(stamp, l.Note)), nil
	}
	return nil, message.Errorf("知らない記録の行の種類 %q", "unknown record line kind %q", l.Kind)
}

func lineEntry(e domain.Entry) *domain.Entry {
	return &e
}

// WHY: 欠けた「実行の終わり」を読むと、トークンの数字に欠けた記録が混ざる
func lineRunEnded(stamp domain.Stamp, l line) (*domain.Entry, error) {
	usage, err := lineUsageValue(l)
	if err != nil {
		return nil, err
	}
	run, err := lineRun(l)
	if err != nil {
		return nil, err
	}
	e, err := lineEnd(stamp, *run, l)
	if err != nil {
		return nil, err
	}
	if string(e.Outcome()) != l.Outcome {
		return nil, message.Errorf("通過判定の値 %q と実行の終わり方 %q が食い違う", "gate decision %q does not match run outcome %q", l.Decision, l.Outcome)
	}
	return lineEntry(e.WithSeat(l.Model, l.Seat).WithUsage(*usage).WithNote(l.Note).WithMovedTree(l.Tree)), nil
}

func lineEnd(stamp domain.Stamp, run domain.Run, l line) (*domain.Entry, error) {
	switch {
	case l.Decision != "":
		e, err := domain.NewJudgedEntry(stamp, run, domain.GateDecision(l.Decision), l.Closes, string(l.StepResult))
		if err != nil {
			return nil, message.Errorf("実行の終わりの行を読めない: %w", "cannot read a run-ended line: %w", err)
		}
		return &e, nil
	case domain.Outcome(l.Outcome) == domain.Deferred:
		return lineEntry(domain.NewDeferredEntry(stamp, run, domain.Reason(l.Reason), lineValue(l.WakeAt))), nil
	case domain.Outcome(l.Outcome) == domain.Reaped:
		return lineEntry(domain.NewReapedEntry(stamp, run, domain.Reason(l.Reason), l.Occupied)), nil
	}
	return nil, message.Errorf("通過判定の値の無い実行の終わりの終わり方 %q は読めない", "cannot read run outcome %q on a run-ended line without a gate decision", l.Outcome)
}

func lineUsageValue(l line) (*domain.Usage, error) {
	switch {
	case l.Usage != nil && l.Model != "":
		usage := domain.NewUsage(l.Usage.Input, l.Usage.Output, l.Usage.Cache)
		return &usage, nil
	case l.Usage == nil && l.UsageMissing != "":
		usage := domain.NewMissingUsage(l.UsageMissing)
		return &usage, nil
	}
	return nil, message.Errorf("実行の終わりの行に、モデルとトークンか、取れない訳のどちらかが無い", "a run-ended line has neither the model and tokens nor the reason they are missing")
}

func lineRun(l line) (*domain.Run, error) {
	if !slices.Contains(domain.StepIDs(), domain.StepID(l.Step)) {
		return nil, message.Errorf("実行の行のステップ %q は表に無い", "step %q on a run line is not in the step table", l.Step)
	}
	run := domain.NewRun(domain.StepID(l.Step), domain.NewTarget(l.Theme, l.Slice), l.Attempt)
	return &run, nil
}

func lineUsageOf(u domain.Usage) (*lineUsage, string) {
	if u.Missing() != "" {
		return nil, u.Missing()
	}
	return &lineUsage{Input: u.Input(), Output: u.Output(), Cache: u.Cache()}, ""
}

func lineTime(i domain.Instant) *time.Time {
	if i.IsZero() {
		return nil
	}
	t := lineClock(i)
	return &t
}

func lineClock(i domain.Instant) time.Time {
	return time.UnixMilli(int64(i)).UTC()
}

func lineValue(t *time.Time) domain.Instant {
	if t == nil {
		return 0
	}
	return lineInstant(*t)
}

func lineInstant(t time.Time) domain.Instant {
	return domain.Instant(t.UnixMilli())
}
