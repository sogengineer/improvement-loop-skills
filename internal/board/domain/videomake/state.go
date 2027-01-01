//declscope:core

package videomake

type Target struct {
	loop, repo string
	number     int
}

func NewTarget(loop, repo string, number int) Target {
	return Target{loop: loop, repo: repo, number: number}
}

func (t Target) Loop() string { return t.loop }

func (t Target) Repo() string { return t.repo }

func (t Target) Number() int { return t.number }

// WHY: 同じ PR は別のループからも見える。ループまで比べると、同じ PR の作り直しを断る
func (t Target) samePull(other Target) bool { return t.repo == other.repo && t.number == other.number }

type Kind string

const (
	KindTooLarge Kind = "too_large"
	KindInternal Kind = "internal"
	KindNoResult Kind = "no_result"
	KindMismatch Kind = "mismatch"
	KindQuota    Kind = "quota"
	KindTimeout  Kind = "timeout"
)

type Failure struct {
	kind           Kind
	field, message string
	resumable      bool
}

func NewFailure(kind Kind, field, message string, resumable bool) Failure {
	return Failure{kind: kind, field: field, message: message, resumable: resumable}
}

func (f Failure) Kind() Kind { return f.kind }

func (f Failure) Field() string { return f.field }

func (f Failure) Message() string { return f.message }

func (f Failure) Resumable() bool { return f.resumable }

// WHY: 作りかけ・できた動画・結果の申告は同じ欄を持つので、型を1つにする
type Job struct {
	id, sha, head string
	target        Target
	order         Order
	failure       *Failure
	path, video   string
	notes         []byte
}

func NewJob(id string, target Target, order Order) Job {
	return Job{id: id, target: target, order: order}
}

// WHY: 渡した注文の指紋。注文のファイルは作る側が書き替えられるので、状態に控える
func (j Job) Sealed(sha string) Job { j.sha = sha; return j }

func (j Job) Headed(head string) Job { j.head = head; return j }

func (j Job) Failed(failure *Failure) Job { j.failure = failure; return j }

// WHY: path は作業フォルダからの相対。絶対の場所を控えると、外のファイルを指せる
func (j Job) Filmed(path, video string, notes []byte) Job {
	j.path, j.video, j.notes = path, video, notes
	return j
}

func (j Job) ID() string { return j.id }

func (j Job) Sha() string { return j.sha }

func (j Job) Head() string { return j.head }

func (j Job) Target() Target { return j.target }

func (j Job) Order() Order { return j.order }

func (j Job) Failure() *Failure { return j.failure }

func (j Job) Path() string { return j.path }

// WHY: できた動画の指紋。付ける前に、照らした後で差し替わっていないかを見る
func (j Job) Video() string { return j.video }

func (j Job) Notes() []byte { return j.notes }

// WHY: last は直前の注文とその PR。動画を消しても残す
type State struct{ made, next, last *Job }

func NewState(made, next, last *Job) State { return State{made: made, next: next, last: last} }

func held(job *Job) (Job, bool) {
	if job == nil {
		return Job{}, false
	}
	return *job, true
}

func (s State) Made() (Job, bool) { return held(s.made) }

func (s State) Next() (Job, bool) { return held(s.next) }

func (s State) Last() (Job, bool) { return held(s.last) }

// WHY: 画面の操作はこの番号を返す。古い画面の番号は合わないので、後の動画に効かない
func (s State) Current() string {
	switch {
	case s.next != nil:
		return s.next.id
	case s.made != nil:
		return s.made.id
	}
	return ""
}

func (s State) Holds(id string) bool {
	return s.next != nil && s.next.id == id || s.made != nil && s.made.id == id
}

type Status string

const (
	StatusIdle          Status = "idle"
	StatusWorking       Status = "working"
	StatusStopped       Status = "stopped"
	StatusRemaking      Status = "remaking"
	StatusRemakeStopped Status = "remakeStopped"
	StatusReady         Status = "ready"
)

func (s State) Status(working bool) Status {
	switch {
	case s.next == nil && s.made == nil:
		return StatusIdle
	case s.next == nil:
		return StatusReady
	case s.made == nil && working:
		return StatusWorking
	case s.made == nil:
		return StatusStopped
	case working:
		return StatusRemaking
	}
	return StatusRemakeStopped
}

type Refusal string

const (
	Accepted            Refusal = ""
	RefusedBusy         Refusal = "busy"
	RefusedOther        Refusal = "other"
	RefusedStale        Refusal = "stale"
	RefusedAttaching    Refusal = "attaching"
	RefusedNotResumable Refusal = "notResumable"
)

func (s State) Ask(id string, target Target, order Order) (State, Refusal) {
	switch {
	case s.made != nil && !s.made.target.samePull(target):
		return s, RefusedOther
	case s.next != nil:
		return s, RefusedBusy
	case s.made != nil:
		return s, RefusedStale
	}
	return s.started(NewJob(id, target, order)), Accepted
}

// WHY: 前の動画は次ができるまで残すので、作りかけだけを替える
func (s State) Remake(current, id string, order Order) (State, Refusal) {
	if current == "" || current != s.Current() {
		return s, RefusedStale
	}
	base := s.made
	if s.next != nil {
		base = s.next
	}
	return s.started(NewJob(id, base.target, order)), Accepted
}

func (s State) started(job Job) State {
	s.next, s.last = &job, &job
	return s
}

func (s State) changed(id string, change func(Job) Job) State {
	if s.next == nil || s.next.id != id {
		return s
	}
	next := change(*s.next)
	s.next = &next
	return s
}

func (s State) Sealed(id, sha string) State {
	return s.changed(id, func(j Job) Job { return j.Sealed(sha) })
}

// WHY: 続きから作る間に PR が進んでも、付ける目印には作り始めの head を入れる
func (s State) Headed(id, head string) State {
	return s.changed(id, func(j Job) Job {
		if j.head != "" {
			return j
		}
		return j.Headed(head)
	})
}

func (s State) Failed(id string, failure Failure) State {
	return s.changed(id, func(j Job) Job { return j.Failed(&failure) })
}

func (s State) Continue(id string) (State, Refusal) {
	switch {
	case s.next == nil || s.next.id != id:
		return s, RefusedStale
	case s.next.failure != nil && !s.next.failure.resumable:
		return s, RefusedNotResumable
	}
	return s.changed(id, func(j Job) Job { return j.Failed(nil) }), Accepted
}

// WHY: 作り直しをやめる操作は、前の動画を消さない
func (s State) Stop(id string) (State, Refusal) {
	if s.next == nil || s.next.id != id {
		return s, RefusedStale
	}
	s.next = nil
	return s, Accepted
}

func (s State) Drop(id string) (State, Refusal) {
	if id == "" || id != s.Current() {
		return s, RefusedStale
	}
	s.made, s.next = nil, nil
	return s, Accepted
}

func (s State) Finished(made Job) State {
	if s.next == nil || s.next.id != made.id {
		return s
	}
	s.made, s.next = &made, nil
	return s
}

// WHY: 作りかけがある間に付けると、付けた後に2本目を持つ
func (s State) Attachable(id string) Refusal {
	switch {
	case s.made == nil || s.made.id != id:
		return RefusedStale
	case s.next != nil:
		return RefusedBusy
	}
	return Accepted
}

func (s State) Attached(id string) State {
	if s.made != nil && s.made.id == id {
		s.made = nil
	}
	return s
}
