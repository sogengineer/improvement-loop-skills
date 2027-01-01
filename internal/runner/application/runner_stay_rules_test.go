//declscope:namespace world

package application_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
)

const stayLook = time.Second * 2

// WHY: 組の番号を 1〜3 にそろえる world の外の残りは、4 以上に置くと子の番号とぶつからない
const stayPid = 7

type stayWorld struct {
	w     *world
	ports application.RunnerPorts
}

func newStayWorld(t *rapid.T) *stayWorld {
	w := newWorld(t)
	w.steps["a"], w.steps["b"] = 5, 5
	return &stayWorld{w: w, ports: w.ports()}
}

func (s *stayWorld) start() *application.Runner {
	r := application.NewRunner(s.ports, worldLimits())
	if err := r.Start(context.Background(), false); err != nil {
		s.w.t.Fatal(err)
	}
	return r
}

func (s *stayWorld) leftover(lane string) { s.w.procs[stayPid] = &worldProc{lane: lane, gen: -1} }

// WHY: 番号を使い回した関係の無いプロセスは、見直しの間も時間が過ぎた後も生きていなければならない
func (s *stayWorld) outsider() {
	s.w.procs[stayPid+1] = &worldProc{foreign: true}
	s.w.foreigns = 1
}

func (s *stayWorld) look(r *application.Runner) {
	s.w.round(r)
	s.w.checkState()
	s.w.now = s.w.now.Add(stayLook)
}

func (s *stayWorld) escalations(lane string) []domain.Entry {
	var out []domain.Entry
	for _, e := range s.w.entries {
		if e.Lane() == lane && (e.Kind() == domain.EscalatedKind || e.Kind() == domain.RunEnded && e.Occupied()) {
			out = append(out, e)
		}
	}
	return out
}

func (s *stayWorld) tells(lane string) bool {
	rows := s.escalations(lane)
	return len(rows) == 1 && strings.Contains(rows[0].Note(), fmt.Sprint(stayPid))
}

func TestALeftoverThatGoesAwayWithinTheWaitCallsNoOneAndHoldsTheStart(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := newStayWorld(t)
		s.leftover("a")
		s.outsider()
		r := s.start()
		looks := s.w.intn(1, 29)
		restart := s.w.intn(0, looks)
		for i := 0; i < looks; i++ {
			if i == restart {
				r = s.start()
			}
			s.look(r)
			if l := s.w.rec.Lane("a"); l.Token() != 0 || l.State() == domain.Escalated {
				t.Fatalf("残りがあるのに起こした・人を呼んだ: %s 番号 %d", l.State(), l.Token())
			}
		}
		delete(s.w.procs, stayPid)
		s.look(r)
		if l := s.w.rec.Lane("a"); !l.Open() || l.Token() != 1 || l.Tries() != 0 || len(s.escalations("a")) != 0 {
			t.Fatalf("残りが消えた次の回りで起こさない: %s 番号 %d %v", l.State(), l.Token(), s.escalations("a"))
		}
	})
}

func TestALeftoverThatStaysEscalatesOnlyAfterTheWaitAndTellsWhatIsLeft(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := newStayWorld(t)
		s.leftover("a")
		s.outsider()
		r := s.start()
		early := s.w.intn(1, 30)
		for i := 0; i < early; i++ {
			s.look(r)
		}
		if l := s.w.rec.Lane("a"); len(s.escalations("a")) != 0 || l.Token() != 0 || l.Tries() != 0 {
			t.Fatalf("1分の前に人に上げた・番号や試行を使った: %s 番号 %d", l.State(), l.Token())
		}
		if !s.w.rec.Lane("b").Open() {
			t.Fatal("片方の見直しの間に、もう片方が起きない")
		}
		s.w.kidEnds(true)
		s.look(r)
		if _, ended := worldEndOf(s.w, "b", 1); !ended || s.w.rec.Lane("a").RanFor() != 0 {
			t.Fatalf("片方の見直しの間に、もう片方が終わらない・見直し中のレーンの合計が増えた: %v", ended)
		}
		for i := early; i <= 31; i++ {
			s.look(r)
		}
		if l := s.w.rec.Lane("a"); l.State() != domain.Escalated || l.Cause() != domain.Occupied || l.Token() != 0 || !s.tells("a") {
			t.Fatalf("1分を過ぎても、残りを添えて人に上げない: %s %q %v", l.State(), l.Cause(), s.escalations("a"))
		}
		if s.w.procs[stayPid] == nil || s.w.procs[stayPid+1] == nil {
			t.Fatal("組の外のプロセスを止めた")
		}
	})
}

func TestTheNoteShortensALongList(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := newStayWorld(t)
		left := s.w.intn(1, 9)
		for i := 0; i < left; i++ {
			s.w.procs[stayPid+i] = &worldProc{lane: "a", gen: -1}
		}
		r := s.start()
		for i := 0; i < 32; i++ {
			r, _ = s.w.round(r)
			s.w.now = s.w.now.Add(stayLook)
		}
		rows := s.escalations("a")
		if len(rows) != 1 {
			t.Fatalf("残りで人に上げた行が %d 本", len(rows))
		}
		note, more := rows[0].Note(), fmt.Sprintf("、ほか %d 個", left-5)
		if shown := strings.Count(note, "、") + 1; left <= 5 && shown != left || left > 5 && (shown != 6 || !strings.HasSuffix(note, more)) {
			t.Fatalf("残り %d 個の文が違う: %q", left, note)
		}
	})
}

func TestALeftoverAfterATimeoutIsLookedAtAgainAndStaysATimeout(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := newStayWorld(t)
		r := s.start()
		s.look(r)
		if !s.w.rec.Lane("a").Open() {
			t.Fatal("起きていない")
		}
		s.leftover("a")
		s.w.now = s.w.now.Add(worldLease)
		s.look(r)
		s.w.stranger()
		for i := s.w.intn(1, 28); i > 0; i-- {
			s.look(r)
			if l := s.w.rec.Lane("a"); !l.Open() || l.Token() != 1 || len(s.escalations("a")) != 0 {
				t.Fatalf("見直しの間に閉じた・人に上げた: %s 番号 %d", l.State(), l.Token())
			}
		}
		stays := s.w.coin()
		if !stays {
			delete(s.w.procs, stayPid)
			s.look(r)
		}
		for i := 0; i < 31 && stays; i++ {
			s.look(r)
		}
		end, ended := worldEndOf(s.w, "a", 1)
		if !ended || end.Reason() != domain.LeaseExpired || end.Occupied() != stays {
			t.Fatalf("時間切れの後に見直した終わりが違う: 終わった %v 理由 %q 居残り %v", ended, end.Reason(), end.Occupied())
		}
		if stays && !s.tells("a") || !stays && len(s.escalations("a")) != 0 {
			t.Fatalf("残ったときだけ、残りを添えて人に上げる: %v %v", stays, s.escalations("a"))
		}
	})
}

func TestARestartedRunnerLooksAgainBeforeCallingAPerson(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := newStayWorld(t)
		s.look(s.start())
		s.leftover("a")
		r := s.start()
		for i := s.w.intn(0, 29); i > 0; i-- {
			s.look(r)
		}
		if s.w.coin() {
			r = s.start()
		}
		s.look(r)
		if len(s.escalations("a")) != 0 {
			t.Fatalf("起こし直した後、見直さずに人に上げた: %v", s.escalations("a"))
		}
		stays := s.w.coin()
		if !stays {
			delete(s.w.procs, stayPid)
		}
		for i := 0; i < 31; i++ {
			s.look(r)
		}
		if l := s.w.rec.Lane("a"); (l.State() == domain.Escalated) != stays || stays && !s.tells("a") {
			t.Fatalf("残れば人に上げ、消えれば進む: 残る %v %s %v", stays, l.State(), s.escalations("a"))
		}
	})
}

func TestAHaltWhileLookingClosesTheNumberAndEndsTheRunner(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := newStayWorld(t)
		r := s.start()
		s.look(r)
		s.leftover("a")
		s.w.now = s.w.now.Add(worldLease)
		s.look(r)
		s.w.humanAppend(domain.NewInstructionEntry(worldLoop(s.w), domain.Halt))
		for i := 0; i < 32; i++ {
			stop, err := r.Round(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if stop == application.RunnerHalted {
				return
			}
			s.w.now = s.w.now.Add(stayLook)
		}
		t.Fatalf("止めた後に、開いている番号が閉じずランナーが終わらない: %s", s.w.rec.Lane("a").State())
	})
}

func TestARetryAfterAnotherLimitStartsTheLookFromTheBeginning(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := newStayWorld(t)
		s.leftover("a")
		r := s.start()
		s.look(r)
		s.w.humanAppend(domain.NewEscalatedEntry(worldLane(s.w, "a"), domain.LimitReached, domain.NoReply, 0))
		s.w.now = s.w.now.Add(time.Duration(s.w.intn(1, 100)) * time.Minute)
		s.w.humanAppend(domain.NewInstructionEntry(worldLane(s.w, "a"), domain.Retry))
		delete(s.w.procs, stayPid)
		s.look(r)
		s.leftover("a")
		s.w.now = s.w.now.Add(worldLease)
		s.look(r)
		if l := s.w.rec.Lane("a"); l.State() == domain.Escalated {
			t.Fatalf("前の見直しの時刻で数えて、すぐ人に上げた: %s %v", l.State(), s.escalations("a"))
		}
	})
}
