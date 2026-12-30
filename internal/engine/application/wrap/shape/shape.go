//declscope:core

// WHY: 型を口と同じパッケージに戻すと、lint が口の替え玉を見つけられなくなる
package shape

import (
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

type Order struct {
	Loop       string
	Project    string
	Round      int
	Lane       string
	Token      int64
	Step       domain.StepID
	Theme      string
	Slice      string
	Attempt    int
	Model      string
	Seat       string
	Cwd        string
	Dirs       []string
	Branch     string
	ResultPath string
	LeaseUntil domain.Instant
}

// WHY: Watch は agent を待つ間を見張り、残りを片付けて、上限で止めたかを返す
type Formal struct {
	Dir     string
	Watch   func(agent func()) (expired bool)
	Outputs func(method string) (finished, passed bool)
}

type CheckResult struct {
	Check         string
	Tree          string
	Passed        bool
	Took          domain.Span
	FullRunReason string
	Reused        bool
}

// WHY: 外の CI には終わっていない検査があるので、通ったか落ちたかだけの CheckResult では表せない
type CIState struct {
	Checks []CICheck
	Runs   []CIRun
}

// WHY: check run か commit status の1件。Job は落ちたログを読む番号（GitHub Actions でなければ 0）
type CICheck struct {
	Name         string
	Done, Failed bool
	Job          int64
}

// WHY: 後のジョブは先のジョブが終わるまで検査に出ないので、GitHub Actions の run も見る
type CIRun struct {
	ID           int64
	Name         string
	Done, Failed bool
	Attempt      int
}

// WHY: 落ちた検査が無く run だけ落ちた（ジョブの出ない落ち）ときは、run の名で数える
func (ci CIState) Outcome() (failed []CICheck, pending bool) {
	for _, c := range ci.Checks {
		pending = pending || !c.Done
		if c.Failed {
			failed = append(failed, c)
		}
	}
	var runs []CICheck
	for _, r := range ci.Runs {
		pending = pending || !r.Done
		if r.Failed {
			runs = append(runs, CICheck{Name: r.Name})
		}
	}
	if len(failed) == 0 {
		failed = runs
	}
	return failed, pending
}

type Outcome struct {
	Lane    string
	Token   int64
	Step    domain.StepID
	Reason  domain.Reason
	Model   string
	Usage   domain.Usage
	WakeAt  string
	Refusal []string
	Reply   string
	Denied  []string
	Checks  []CheckResult
	Result  *result.Step
}
