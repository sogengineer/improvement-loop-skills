//declscope:core

package videomake

import (
	"reflect"
	"strconv"
	"testing"

	"pgregory.net/rapid"
)

func TestAnyOrderOfStepsKeepsOneVideoAndTheLastOrder(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		state, serial := NewState(nil, nil, nil), 0
		lastAsked := ""
		for steps := rapid.IntRange(1, 40).Draw(t, "steps"); serial < steps; {
			serial++
			fresh := "v" + strconv.Itoa(serial)
			made, _ := state.Made()
			id := rapid.SampledFrom([]string{state.Current(), made.ID(), "old"}).Draw(t, "id")
			raw := rapid.SampledFrom([]string{"a", "b", "c"}).Draw(t, "order")
			order := NewOrder([]byte(raw), "", "", "", 0, nil)
			target := NewTarget("loop", "o/r", rapid.IntRange(1, 2).Draw(t, "pr"))
			before := state
			var refused Refusal
			op := rapid.SampledFrom([]string{"ask", "remake", "continue", "stop", "drop", "finish", "attach", "fail"}).Draw(t, "op")
			switch op {
			case "ask":
				state, refused = state.Ask(fresh, target, order)
			case "remake":
				state, refused = state.Remake(id, fresh, order)
			case "continue":
				state, refused = state.Continue(id)
			case "stop":
				state, refused = state.Stop(id)
			case "drop":
				state, refused = state.Drop(id)
			case "finish":
				job := NewJob(id, target, order)
				if next, has := state.Next(); has && next.ID() == id {
					job = next
				}
				state = state.Finished(job)
			case "attach":
				if state.Attachable(id) == Accepted {
					state = state.Attached(id)
				}
			case "fail":
				state = state.Failed(id, NewFailure(KindMismatch, "", "", rapid.Bool().Draw(t, "resumable")))
			}
			if (op == "ask" || op == "remake") && refused == Accepted {
				lastAsked = raw
			}
			checkState(t, before, state, op, refused, lastAsked)
		}
	})
}

func checkState(t *rapid.T, before, after State, op string, refused Refusal, lastAsked string) {
	if after.made != nil && after.next != nil && !after.made.target.samePull(after.next.target) {
		t.Fatalf("2つの PR の動画を持った: %+v %+v", after.made, after.next)
	}
	if before.made != nil && (after.made == nil || after.made.id != before.made.id) && op != "drop" && op != "attach" && op != "finish" {
		t.Fatalf("%s で前の動画が無くなった", op)
	}
	if op == "attach" && before.made != nil && after.made == nil && before.next != nil {
		t.Fatal("作り直している間に付けた")
	}
	if refused != Accepted && !reflect.DeepEqual(before, after) {
		t.Fatalf("断ったのに状態が変わった: %s %s", op, refused)
	}
	if last, has := after.Last(); lastAsked != "" && (!has || string(last.Order().Raw()) != lastAsked) {
		t.Fatalf("%s で直前の注文が消えたか替わった", op)
	}
}

func TestStatusFollowsWhatIsHeld(t *testing.T) {
	asked := pending(allOpen())
	finished := asked.Finished(NewJob("v1", NewTarget("loop", "o/r", 1), allOpen()))
	remaking, _ := finished.Remake("v1", "v2", allOpen())
	for _, c := range []struct {
		state   State
		working bool
		want    Status
	}{
		{NewState(nil, nil, nil), false, StatusIdle},
		{asked, true, StatusWorking},
		{asked, false, StatusStopped},
		{remaking, true, StatusRemaking},
		{remaking, false, StatusRemakeStopped},
		{finished, false, StatusReady},
	} {
		if got := c.state.Status(c.working); got != c.want {
			t.Errorf("%s でなく %s", c.want, got)
		}
	}
}

func TestAHeadIsKeptFromTheStartAndAFailureThatCannotResumeStays(t *testing.T) {
	state := pending(allOpen()).Headed("v1", "head2")
	if next, _ := state.Next(); next.Head() != "head1" {
		t.Errorf("作り始めの head が替わった: %s", next.Head())
	}
	stuck := state.Failed("v1", NewFailure("voice_unavailable", "", "", false))
	if _, refused := stuck.Continue("v1"); refused != RefusedNotResumable {
		t.Errorf("続けられない失敗を続けた: %s", refused)
	}
}
