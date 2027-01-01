//declscope:core

package boardview_test

import (
	"testing"

	"github.com/sogengineer/improvement-loop-skills/internal/board/application/boardview"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/engine"
	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

func pull(state string) result.Step {
	return result.Step{Publish: &result.Publish{Number: 7, State: state}}
}

func TestAFinishedLoopAsksForNothing(t *testing.T) {
	merged := newRecord(t, 1)
	merged.intake("r1", "甲")
	merged.run("r1/甲", domain.StepPublish, 1, domain.GatePass, pull("merged"))
	merged.run("r1", domain.StepRetro, 1, domain.GatePass, result.Step{})
	left := newRecord(t, 1)
	left.add(domain.NewEscalatedEntry(left.stamp("", 0), domain.RunTimeLimit, "", 0).WithNote(engine.FollowEndNote))
	for name, r := range map[string]*record{"全部マージした": merged, "追うのをやめた": left} {
		for _, held := range []bool{true, false} {
			if v := r.view(boardview.Snapshot{Held: held}); v.Runner.State != "finished" || v.Runner.CanResume || v.Runner.CanHalt || v.Turns != 0 {
				t.Errorf("%s（ロック %v）: %+v 対応待ち %d", name, held, v.Runner, v.Turns)
			}
		}
	}
}

func TestTheBoardTellsWhatIsLeftInTheWorktree(t *testing.T) {
	for _, note := range []string{"", "残っている: 7:node"} {
		r := newRecord(t, 1)
		r.intake("r1", "甲")
		if !r.add(domain.NewEscalatedEntry(r.stamp("r1/甲", 0), domain.Occupied, "", 0).WithNote(note)) {
			t.Fatal("エスカレーションを積めない")
		}
		turns := themeOf(t, r.view(boardview.Snapshot{Held: true}), "甲").Turns
		want := "前の実行のプログラムが、作業の場所で動いたままです。"
		if note != "" {
			want += " " + note
		}
		if len(turns) != 1 || turns[0].Escalation == nil || turns[0].Escalation.What != want {
			t.Fatalf("残り %q の説明が違う: %+v", note, turns)
		}
	}
}

func TestEarlierRoundKeepsAThemeThatAwaitsTheHuman(t *testing.T) {
	r := newRecord(t, 2)
	r.intake("r1", "問うた", "済んだ")
	r.run("r1/済んだ", domain.StepPublish, 1, domain.GatePass, pull("merged"))
	r.run("r1/問うた", domain.StepDesign, 1, domain.GateAsk, result.Step{})
	r.run("r1", domain.StepRetro, 1, domain.GatePass, result.Step{})
	r.intake("r2", "次")
	v := r.view(boardview.Snapshot{Held: true})
	if v.Round.Number != 2 || len(v.Themes) != 2 || v.Themes[0].Title != "問うた" || v.Turns != 1 {
		t.Fatalf("前の周: %+v 対応待ち %d %+v", v.Round, v.Turns, v.Themes)
	}
}

func TestThemeIsPausedWhileTheRunnerAwaitsAResume(t *testing.T) {
	r := newRecord(t, 1)
	r.intake("r1", "甲")
	for held, want := range map[bool]string{true: "waiting", false: "paused"} {
		if th := themeOf(t, r.view(boardview.Snapshot{Held: held}), "甲"); th.State != want {
			t.Errorf("ロック %v のテーマ %s（%s のはず）", held, th.State, want)
		}
	}
}

func TestReceivedIsShownOnlyWhileTheLaneWaitsForTheRunner(t *testing.T) {
	r := newRecord(t, 1)
	r.intake("r1", "甲")
	r.run("r1/甲", domain.StepDesign, 1, domain.GateAsk, result.Step{})
	r.add(domain.NewAnsweredEntry(r.stamp("r1/甲", 0), `{"question":"q1","choice":"a"}`))
	if !r.add(domain.NewEscalatedEntry(r.stamp("r1/甲", 0), domain.LimitReached, domain.NoReply, 0)) {
		t.Fatal("答えの後のエスカレーションを積めない")
	}
	if th := themeOf(t, r.view(boardview.Snapshot{Held: true}), "甲"); th.Received != nil || th.State != "escalated" {
		t.Fatalf("行き詰まったレーンに、受け付けたと出す: %+v", th)
	}
}

func TestHaltIsOfferedOnlyWhileAThemeIsUnfinished(t *testing.T) {
	r := newRecord(t, 1)
	r.intake("r1", "甲")
	for _, want := range []bool{true, false} {
		if v := r.view(boardview.Snapshot{Held: true}); v.Runner.State != "idle" || v.Runner.CanHalt != want {
			t.Fatalf("止める操作 %+v（%v のはず）", v.Runner, want)
		}
		if want {
			r.run("r1/甲", domain.StepPublish, 1, domain.GatePass, pull("open"))
		}
	}
}

func TestQuittingTheMainMergeIsNotAbandoningTheTheme(t *testing.T) {
	r := newRecord(t, 1)
	r.intake("r1", "甲")
	r.run("r1/甲", domain.StepPublish, 1, domain.GatePass, pull("open"))
	r.run("r1/甲/main-1", domain.StepPublish, 1, domain.GateAsk, result.Step{})
	if !r.add(domain.NewInstructionEntry(r.stamp("r1/甲/main-1", 0), domain.Abandon)) {
		t.Fatal("取り込みをやめる指示を積めない")
	}
	r.run("r1/甲/main-2", domain.StepPublish, 1, domain.GatePass, pull("closed"))
	if th := themeOf(t, r.view(boardview.Snapshot{Held: true}), "甲"); th.AbandonedWhy == nil || *th.AbandonedWhy != "PR がマージされずに閉じられた" {
		t.Fatalf("やめた理由: %s %v", th.State, th.AbandonedWhy)
	}
}

func TestMedianCountsOnlyTheRunsThatMovedOn(t *testing.T) {
	r := newRecord(t, 1)
	r.intake("r1", "甲", "乙", "丙")
	for _, name := range []string{"甲", "乙", "丙"} {
		for range [3]int{} {
			r.run("r1/"+name, domain.StepDesign, 50, domain.GateRedo, result.Step{})
		}
		r.run("r1/"+name, domain.StepDesign, 9, domain.GatePass, designResult(one))
	}
	if m := r.view(boardview.Snapshot{Held: true}).Steps[1].Minutes; m == nil || *m != 9 {
		t.Fatalf("設計のまん中の値: %v", m)
	}
}
