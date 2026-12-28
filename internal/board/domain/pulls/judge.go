//declscope:core

package pulls

// WHY: ゼロ値はどの欄も止まる側なので、渡し忘れた事実でマージしてよいにならない
type Facts struct {
	waiting  bool
	pulling  bool
	same     bool
	direct   bool
	draft    bool
	needed   bool
	approved bool
	state    State
	conflict Conflict
	checks   Checks
}

func NewFacts(waiting, pulling bool) Facts {
	return Facts{waiting: waiting, pulling: pulling}
}

func (f Facts) Seeing(state State, same, draft bool, conflict Conflict, checks Checks) Facts {
	f.state, f.same, f.draft, f.conflict, f.checks = state, same, draft, conflict, checks
	return f
}

// WHY: マージキューを使う先だと、gh は --auto が無くても自動マージを有効にし、確かめた後の中身まで入る
func (f Facts) Direct(direct bool) Facts {
	f.direct = direct
	return f
}

func (f Facts) WithApproval(needed, approved bool) Facts {
	f.needed, f.approved = needed, approved
	return f
}

// WHY: 上から順に当てる。GitHub が語を増やしても止まるように、通す語だけを並べる
func Judge(f Facts) Result {
	switch {
	case !f.waiting:
		return ResultRefused
	case f.state != StateOpen:
		return ResultClosed
	case !f.same:
		return ResultMoved
	case !f.direct:
		return ResultQueue
	case f.draft:
		return ResultDraft
	case f.pulling:
		return ResultBusy
	case f.conflict == ConflictFound:
		return ResultConflict
	case f.conflict != ConflictNone:
		return ResultUnknown
	case f.checks != ChecksPassed && f.checks != ChecksNone:
		return ResultChecks
	case f.needed && !f.approved:
		return ResultUnapproved
	}
	return Pass
}

// WHY: ほかに止まる理由があるのに計算中を待つと、結果の変わらない待ちで後ろの要求が遅れる
func (f Facts) AwaitsConflict() bool {
	if f.conflict != ConflictUnknown {
		return false
	}
	f.conflict = ConflictNone
	return Judge(f) == Pass
}
