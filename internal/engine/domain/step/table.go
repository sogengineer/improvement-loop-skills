//declscope:core

package step

import "github.com/sogengineer/improvement-loop-skills/internal/record/domain"

type TargetKind string

const (
	PerRound TargetKind = "round"
	PerTheme TargetKind = "theme"
	PerSlice TargetKind = "slice"
)

type Actor string

const (
	ByAgent  Actor = "agent"
	ByEngine Actor = "engine"
)

type Row struct {
	id       domain.StepID
	target   TargetKind
	actor    Actor
	template string
	tries    int
	lease    int
	back     domain.StepID
}

func (r Row) ID() domain.StepID   { return r.id }
func (r Row) Target() TargetKind  { return r.target }
func (r Row) Actor() Actor        { return r.actor }
func (r Row) Template() string    { return r.template }
func (r Row) Tries() int          { return r.tries }
func (r Row) LeaseMinutes() int   { return r.lease }
func (r Row) Back() domain.StepID { return r.back }

const (
	triesDefault   = 3
	triesImplement = 5
	leaseDefault   = 20
	leaseLong      = 60
	leaseImplement = 90
)

// WHY: PR の公開のリースを CI を待つ40分より短くすると、待っている途中でリースが切れる
func Table() []Row {
	return []Row{
		{id: domain.StepIntake, target: PerRound, actor: ByAgent, template: "intake", tries: triesDefault, lease: leaseDefault},
		{id: domain.StepDesign, target: PerTheme, actor: ByAgent, template: "design", tries: triesDefault, lease: leaseDefault},
		{id: domain.StepImplement, target: PerSlice, actor: ByAgent, template: "implement", tries: triesImplement, lease: leaseImplement, back: domain.StepDesign},
		{id: domain.StepCheck, target: PerTheme, actor: ByEngine, tries: triesDefault, lease: leaseLong, back: domain.StepImplement},
		{id: domain.StepReview, target: PerTheme, actor: ByAgent, template: "review", tries: triesDefault, lease: leaseDefault, back: domain.StepImplement},
		{id: domain.StepAccept, target: PerTheme, actor: ByAgent, template: "accept", tries: triesDefault, lease: leaseLong, back: domain.StepImplement},
		{id: domain.StepPublish, target: PerTheme, actor: ByEngine, tries: triesDefault, lease: leaseLong, back: domain.StepImplement},
		{id: domain.StepRetro, target: PerRound, actor: ByAgent, template: "retro", tries: triesDefault, lease: leaseDefault},
	}
}
