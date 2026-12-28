//go:build unix

//declscope:core

package scenario

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	"github.com/sogengineer/improvement-loop-skills/internal/engine/application/result"
)

//declscope:shared
type capability string

//declscope:shared
const (
	capBoard      capability = "画面のデータ"
	capQuarantine capability = "不安定なテストの隔離"
	capOldFormat  capability = "古い形のループの見分け"
	capSeat       capability = "使用量の上限での席の替え"
)

//declscope:shared
type loopSystem interface {
	name() string
	has(c capability) bool
	runner(w *world, resume bool) *exec.Cmd
	instruct(w *world, lane, instruction string)
	answer(w *world, lane string, a result.Answer)
	recordPath(w *world) string
	lanes(w *world) map[string]string
	screen(w *world) screenView
}

//declscope:shared
type screenView struct {
	themes    map[string]screenTheme
	questions []string
	abandoned []string
	texts     []string
}

//declscope:shared
type screenTheme struct {
	state string
	title string
	turns int
}

//declscope:shared
type standinSystem struct{}

func (standinSystem) name() string { return "波1の替え玉" }

func (standinSystem) has(capability) bool { return false }

func (standinSystem) runner(w *world, resume bool) *exec.Cmd {
	self, err := os.Executable()
	if err != nil {
		w.t.Fatal(err)
	}
	cmd := exec.Command(self)
	cmd.Env = append(append([]string(nil), w.env...), mainRoleEnv+"="+mainRoleRunner, standinRootEnv+"="+w.root,
		standinResumeEnv+"="+strconv.FormatBool(resume), standinLeaseEnv+"="+strconv.FormatInt(w.leaseMS, 10))
	cmd.Dir = w.root
	return cmd
}

func (standinSystem) instruct(w *world, lane, instruction string) {
	if err := standinInstruct(w.loop, lane, instruction); err != nil {
		w.t.Fatal(err)
	}
}

func (standinSystem) answer(w *world, lane string, a result.Answer) {
	if err := standinAnswer(w.loop, lane, a); err != nil {
		w.t.Fatal(err)
	}
}

func (standinSystem) recordPath(w *world) string {
	return filepath.Join(w.loop, standinRecordName)
}

func (standinSystem) lanes(w *world) map[string]string {
	return standinLaneStates(w.entries())
}

func (standinSystem) screen(*world) screenView {
	return screenView{}
}
