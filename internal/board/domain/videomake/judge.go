//declscope:core

package videomake

import (
	"slices"
	"strings"
)

// WHY: 超える動画は GitHub の無料のプランで本文に付けられない
const MaxBytes int64 = 10 << 20

// WHY: 大きさと指紋は結果の申告でなく実物から取る
type File struct {
	size int64
	sha  string
}

func NewFile(size int64, sha string) File { return File{size: size, sha: sha} }

func (f File) Sha() string { return f.sha }

// WHY: claim はエージェントの申告。order_sha と使った題・声・速さを、注文と同じ形で持つ
type Report struct {
	outcome string
	claim   Job
	decided []string
}

func NewReport(outcome string, claim Job, decided []string) Report {
	return Report{outcome: outcome, claim: claim, decided: slices.Clone(decided)}
}

func (r Report) Path() string { return r.claim.path }

// WHY: 上へ出る場所と絶対の場所は、実物を読めたと言われても通さない
func localPath(path string) bool {
	return path != "" && !strings.HasPrefix(path, "/") && !slices.Contains(strings.Split(path, "/"), "..")
}

// WHY: エージェントの言う「できた」は使わない。注文と実物に合う物だけを通す
func (s State) Judge(id string, report *Report, file File) (Job, Failure, bool) {
	if s.next == nil || s.next.id != id || report == nil {
		return Job{}, NewFailure(KindNoResult, "", "", true), false
	}
	if failure, bad := s.next.fault(*report, file); bad {
		return Job{}, failure, false
	}
	got := report.claim
	return s.next.Filmed(got.path, got.video, got.notes), Failure{}, true
}

func (j Job) fault(report Report, file File) (Failure, bool) {
	got := report.claim
	switch {
	case got.id != j.id || got.sha == "" || got.sha != j.sha:
		return NewFailure(KindMismatch, "order", "", true), true
	case report.outcome == "failed" && got.failure != nil:
		return *got.failure, true
	case report.outcome != "made":
		return NewFailure(KindNoResult, "", "", true), true
	}
	field := j.order.differs(got.order)
	for _, delegated := range j.order.delegated() {
		if field == "" && !slices.Contains(report.decided, delegated) {
			field = delegated
		}
	}
	switch {
	case field != "":
	case !localPath(got.path) || file.size <= 0:
		field = "video"
	case file.size > MaxBytes:
		return NewFailure(KindTooLarge, "video", "", true), true
	case file.sha != got.video:
		field = "video"
	default:
		return Failure{}, false
	}
	return NewFailure(KindMismatch, field, "", true), true
}

// WHY: 違う欄の名を返す。空は注文どおり
func (o Order) differs(used Order) string {
	switch {
	case used.title == "" || o.title != "" && o.title != used.title:
		return "title"
	case o.speaker != "" && (o.speaker != used.speaker || o.voiceName != used.voiceName):
		return "voice"
	case o.speed != 0 && o.speed != used.speed:
		return "speed"
	}
	return ""
}
