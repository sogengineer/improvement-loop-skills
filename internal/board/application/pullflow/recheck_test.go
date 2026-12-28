//declscope:core

package pullflow

import (
	"slices"
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/pulls"
)

// WHY: check が要求を引いた後の2回目は、確かめが済んで送る前にあたる
func (w *fakeWorld) betweenCheckAndSend(act func()) {
	reads, theme := 0, w.flow.Theme
	w.flow.Theme = func(loop, lane string) (Theme, bool) {
		reads++
		if reads == 2 {
			act()
		}
		return theme(loop, lane)
	}
}

func (w *fakeWorld) whileComputing(number, until int, act func()) {
	w.github.pulls[number].Conflict = "unknown"
	w.onWait = func() {
		if w.waits == 1 {
			act()
		}
		if w.waits == until {
			w.github.pulls[number].Conflict = "none"
		}
	}
}

func TestMergeObeysApprovalRequiredWhileChecking(t *testing.T) {
	w := newFakeWorld()
	asked := w.theme("a", 1)
	w.whileComputing(1, 10, func() { w.needed = true })
	wantResults(t, w.run(asked), pulls.ResultUnapproved)
	if len(w.github.merges) != 0 {
		t.Fatal(w.github.merges)
	}
}

func TestMergeRefusesAWithdrawalOnceItIsSending(t *testing.T) {
	w := newFakeWorld()
	w.needed = true
	asked := w.theme("a", 1)
	if got := w.flow.Act("l", "a", actApprove, asked.Pulls); got != actRecorded {
		t.Fatal(got)
	}
	withdrawn := ""
	w.betweenCheckAndSend(func() { withdrawn = w.flow.Act("l", "a", actWithdraw, asked.Pulls) })
	wantResults(t, w.run(asked), pulls.ResultMerged)
	if withdrawn != "busy" || len(w.record.marks) != 1 {
		t.Fatal(withdrawn, w.record.marks)
	}
}

func (w *fakeWorld) switchRequired(repo string) string {
	return w.flow.SwitchApprove(repo, func() error { return nil })
}

func TestOnlyWhatTouchesTheSentPullsIsBusy(t *testing.T) {
	w := newFakeWorld()
	asked, other := w.theme("a", 1), w.theme("b", 2)
	during := map[string]string{}
	w.github.merge = func(number int) error {
		during["同じ PR の取り消し"] = w.flow.Act("l", "a", actWithdraw, asked.Pulls)
		during["同じリポジトリの切り替え"] = w.switchRequired(fakeRepo)
		during["別の PR の取り消し"] = w.flow.Act("l", "b", actWithdraw, other.Pulls)
		during["別のリポジトリの切り替え"] = w.switchRequired("o/s")
		during["Approve"] = w.flow.Act("l", "a", actApprove, asked.Pulls)
		w.github.pulls[number].State = string(pulls.StateMerged)
		return nil
	}
	wantResults(t, w.run(asked), pulls.ResultMerged)
	for name, want := range map[string]string{
		"同じ PR の取り消し": "busy", "同じリポジトリの切り替え": "busy",
		"別の PR の取り消し": "recorded", "別のリポジトリの切り替え": "recorded", "Approve": "recorded",
	} {
		if during[name] != want {
			t.Errorf("%s: %q（%q のはず）", name, during[name], want)
		}
	}
	if got := w.flow.Act("l", "a", actWithdraw, asked.Pulls); got != actRecorded {
		t.Error("終わった後の取り消し", got)
	}
	if got := w.switchRequired(fakeRepo); got != actRecorded {
		t.Error("終わった後の切り替え", got)
	}
	if got := w.switchUnwritable(); got != "failed" {
		t.Error("書けないとき", got)
	}
}

func (w *fakeWorld) switchUnwritable() string {
	return w.flow.SwitchApprove(fakeRepo, func() error { return errLost })
}

// WHY: 返事が失われても、聞き直して「入った」と読めたら信じる。分からないことにすると、後ろの PR まで止まる
func TestMergeBelievesWhatItReadsWhenTheReplyIsLost(t *testing.T) {
	for want, base := range map[pulls.Result]string{pulls.ResultMerged: "main", pulls.ResultElsewhere: "release"} {
		w := newFakeWorld()
		first, second := w.theme("a", 1), w.theme("b", 2)
		w.github.merge = func(number int) error {
			w.github.pulls[number].State = string(pulls.StateMerged)
			if number == 1 {
				w.github.pulls[number].Base = base
			}
			return errLost
		}
		wantResults(t, w.run(first, second), want, pulls.ResultMerged)
	}
}

func TestMergeDoesNotCallATimeoutARefusal(t *testing.T) {
	w := newFakeWorld()
	first, second := w.theme("a", 1), w.theme("b", 2)
	w.github.merge = func(number int) error {
		if number == 1 {
			return errLost
		}
		w.github.pulls[number].State = string(pulls.StateMerged)
		return nil
	}
	wantResults(t, w.run(first, second), pulls.ResultUnsure, pulls.ResultUnsent)
	if !slices.Equal(w.github.merges, []string{"1 h1"}) || w.waits != 0 {
		t.Fatal(w.github.merges, w.waits)
	}
}

func TestMergeTellsWhenItLandedElsewhere(t *testing.T) {
	w := newFakeWorld()
	first, second := w.theme("a", 1), w.theme("b", 2)
	w.betweenCheckAndSend(func() { w.github.pulls[1].Base = "release" })
	wantResults(t, w.run(first, second), pulls.ResultElsewhere, pulls.ResultMerged)
}

func TestMergeReadsTheChecksAgainAfterWaiting(t *testing.T) {
	w := newFakeWorld()
	asked := w.theme("a", 1)
	w.whileComputing(1, 10, func() { w.github.checks[fakeHead(1)] = pulls.ChecksFailed })
	wantResults(t, w.run(asked), pulls.ResultChecks)
	if len(w.github.merges) != 0 {
		t.Fatal(w.github.merges)
	}
}

func TestMergeReadsTheChecksOfTheSecondPullAgain(t *testing.T) {
	w := newFakeWorld()
	first, second := w.theme("a", 1), w.theme("b", 2)
	w.github.merge = func(number int) error {
		w.github.pulls[number].State = string(pulls.StateMerged)
		if number == 1 {
			w.github.pulls[2].Conflict = "unknown"
		}
		return nil
	}
	w.onWait = func() {
		w.github.checks[fakeHead(2)] = pulls.ChecksRunning
		if w.waits == 10 {
			w.github.pulls[2].Conflict = "none"
		}
	}
	wantResults(t, w.run(first, second), pulls.ResultMerged, pulls.ResultChecks)
	if !slices.Equal(w.github.merges, []string{"1 h1"}) {
		t.Fatal(w.github.merges)
	}
}
