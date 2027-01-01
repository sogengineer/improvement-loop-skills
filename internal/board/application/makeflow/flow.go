//declscope:core

// WHY: VideoFlow はアプリの中だけで GitHub へ書く。作る側はブラウザ版でも動き、書かないので分ける
package makeflow

import (
	"crypto/rand"
	"encoding/hex"
	"slices"

	"github.com/sogengineer/improvement-loop-skills/internal/board/domain/videomake"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

const idBytes = 16

var errStillWorking = message.Errorf("前の動画作りが止まらない", "the previous video work did not stop")

type Flow struct {
	Store Store
	// WHY: gate の中で呼ぶ。作業のロックを持たせて戻らないと、頼んだのに止まって見える
	Start func(id string) error
	// WHY: 動画のフォルダで働くプロセスを全部止め、作業のロックを空けて戻る
	Halt func(id string) error
}

type Held struct {
	Video string
	Dir   string
	Head  string
}

func (f *Flow) locked(do func(videomake.State) error) error {
	release, err := f.Store.Gate()
	if err != nil {
		return err
	}
	defer release()
	state, err := f.Store.Load()
	if err != nil {
		return err
	}
	return do(state)
}

// WHY: 付けている間に消すか作り直すと、上げている写しと残すべき動画が消える
func (f *Flow) act(do func(videomake.State) (videomake.Refusal, error)) (refused videomake.Refusal, err error) {
	err = f.locked(func(state videomake.State) error {
		if f.Store.Attaching() {
			refused = videomake.RefusedAttaching
			return nil
		}
		refused, err = do(state)
		return err
	})
	return refused, err
}

func (f *Flow) Ask(target videomake.Target, order videomake.Order) (videomake.Refusal, error) {
	return f.act(func(state videomake.State) (videomake.Refusal, error) {
		id, err := newID()
		if err != nil {
			return videomake.Accepted, err
		}
		after, refused := state.Ask(id, target, order)
		if refused != videomake.Accepted {
			return refused, nil
		}
		if f.Store.Working() {
			return videomake.RefusedBusy, nil
		}
		return refused, f.begin(after, id, order, "")
	})
}

func (f *Flow) Remake(current string, order videomake.Order) (videomake.Refusal, error) {
	return f.act(func(state videomake.State) (videomake.Refusal, error) {
		id, err := newID()
		if err != nil {
			return videomake.Accepted, err
		}
		after, refused := state.Remake(current, id, order)
		if refused != videomake.Accepted {
			return refused, nil
		}
		old, had := state.Next()
		if !had {
			return refused, f.begin(after, id, order, "")
		}
		if err := f.halt(old.ID()); err != nil {
			return refused, err
		}
		return refused, f.begin(after, id, order, old.ID())
	})
}

// WHY: フォルダを先に作って状態を後で替える。間で落ちた物は、指されないので片付く
func (f *Flow) begin(state videomake.State, id string, order videomake.Order, old string) error {
	sha, err := f.Store.Open(id, order)
	if err != nil {
		return err
	}
	state = state.Sealed(id, sha)
	if err := f.Store.Save(state); err != nil {
		return err
	}
	if old != "" {
		if err := f.Store.Remove(old); err != nil {
			return err
		}
	}
	return f.start(state, id)
}

func (f *Flow) start(state videomake.State, id string) error {
	err := f.Start(id)
	if err == nil {
		return nil
	}
	if saved := f.Store.Save(state.Failed(id, videomake.NewFailure(videomake.KindInternal, "", err.Error(), true))); saved != nil {
		return saved
	}
	return message.Errorf("動画作りを始められない: %w", "cannot start making the video: %w", err)
}

func (f *Flow) halt(id string) error {
	if err := f.Halt(id); err != nil {
		return message.Errorf("動画作りを止められない: %w", "cannot stop making the video: %w", err)
	}
	if f.Store.Working() {
		return errStillWorking
	}
	return nil
}

func (f *Flow) Continue(id string) (videomake.Refusal, error) {
	return f.act(func(state videomake.State) (videomake.Refusal, error) {
		after, refused := state.Continue(id)
		if refused != videomake.Accepted {
			return refused, nil
		}
		if f.Store.Working() {
			return videomake.RefusedBusy, nil
		}
		// WHY: 通らない結果を残すと、wakarium は作り終えたと見て同じ物を返す
		if _, _, passed := f.judge(state, id); !passed {
			if err := f.Store.Forget(id); err != nil {
				return refused, err
			}
		}
		if err := f.Store.Save(after); err != nil {
			return refused, err
		}
		return refused, f.start(after, id)
	})
}

func (f *Flow) Stop(id string) (videomake.Refusal, error) {
	return f.act(func(state videomake.State) (videomake.Refusal, error) {
		after, refused := state.Stop(id)
		if refused != videomake.Accepted {
			return refused, nil
		}
		return refused, f.discard(after, id)
	})
}

func (f *Flow) Drop(id string) (videomake.Refusal, error) {
	return f.act(func(state videomake.State) (videomake.Refusal, error) {
		after, refused := state.Drop(id)
		if refused != videomake.Accepted {
			return refused, nil
		}
		ids := []string{id}
		if made, has := state.Made(); has && made.ID() != id {
			ids = append(ids, made.ID())
		}
		return refused, f.discard(after, ids...)
	})
}

// WHY: 止めきってから状態を替え、最後に消す。途中で落ちた物は次の片付けで消える
func (f *Flow) discard(state videomake.State, ids ...string) error {
	if err := f.halt(ids[0]); err != nil {
		return err
	}
	if err := f.Store.Save(state); err != nil {
		return err
	}
	for _, id := range ids {
		if err := f.Store.Remove(id); err != nil {
			return err
		}
	}
	return nil
}

// WHY: 作業と付ける間は、そのプロセスがフォルダを使っているので片付けない
func (f *Flow) Look() (videomake.State, videomake.Status, error) {
	seen, status := videomake.NewState(nil, nil, nil), videomake.StatusIdle
	err := f.locked(func(state videomake.State) error {
		working := f.Store.Working()
		seen, status = state, state.Status(working)
		if working || f.Store.Attaching() {
			return nil
		}
		return f.sweep(state)
	})
	return seen, status, err
}

func (f *Flow) sweep(state videomake.State) error {
	ids, err := f.Store.Jobs()
	if err != nil {
		return err
	}
	for _, id := range slices.DeleteFunc(ids, state.Holds) {
		if err := f.halt(id); err != nil {
			return err
		}
		if err := f.Store.Remove(id); err != nil {
			return err
		}
	}
	return nil
}

func (f *Flow) Head(id, head string) error {
	return f.locked(func(state videomake.State) error {
		return f.Store.Save(state.Headed(id, head))
	})
}

func (f *Flow) judge(state videomake.State, id string) (videomake.Job, videomake.Failure, bool) {
	report := f.Store.Report(id)
	file := videomake.NewFile(0, "")
	if report != nil {
		if _, found, ok := f.Store.Video(id, report.Path()); ok {
			file = found
		}
	}
	return state.Judge(id, report, file)
}

func (f *Flow) Passes(id string) (passed bool, err error) {
	err = f.locked(func(state videomake.State) error {
		_, _, passed = f.judge(state, id)
		return nil
	})
	return passed, err
}

// WHY: release は作業のロックを放す。gate の外で放すと、次の頼みがまだ作業中と見る
func (f *Flow) Settle(id string, cause *videomake.Failure, release func()) error {
	return f.locked(func(state videomake.State) error {
		defer release()
		if next, has := state.Next(); !has || next.ID() != id {
			return nil
		}
		made, failure, passed := f.judge(state, id)
		if !passed {
			if cause != nil {
				failure = *cause
			}
			return f.Store.Save(state.Failed(id, failure))
		}
		old, had := state.Made()
		if err := f.Store.Save(state.Finished(made)); err != nil {
			return err
		}
		if had {
			return f.Store.Remove(old.ID())
		}
		return nil
	})
}

func (f *Flow) Video(id string) (path string, found bool, err error) {
	err = f.locked(func(state videomake.State) error {
		if made, has := state.Made(); has && made.ID() == id {
			path, _, found = f.Store.Video(id, made.Path())
		}
		return nil
	})
	return path, found, err
}

// WHY: done を呼ぶまで付けるロックを持つ。attached は付いたと確かめた時だけ真にする
func (f *Flow) Attach(id string) (held Held, done func(attached bool) error, refused videomake.Refusal, err error) {
	refused, err = f.act(func(state videomake.State) (videomake.Refusal, error) {
		if refused := state.Attachable(id); refused != videomake.Accepted {
			return refused, nil
		}
		made, _ := state.Made()
		path, file, ok := f.Store.Video(id, made.Path())
		if !ok || file.Sha() != made.Video() {
			return videomake.RefusedStale, nil
		}
		release, ok := f.Store.HoldAttach()
		if !ok {
			return videomake.RefusedAttaching, nil
		}
		held = Held{Video: path, Dir: f.Store.Dir(id), Head: made.Head()}
		done = func(attached bool) error {
			defer release()
			if !attached {
				return nil
			}
			return f.locked(func(now videomake.State) error {
				if err := f.Store.Save(now.Attached(id)); err != nil {
					return err
				}
				return f.Store.Remove(id)
			})
		}
		return videomake.Accepted, nil
	})
	return held, done, refused, err
}

func newID() (string, error) {
	raw := make([]byte, idBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", message.Errorf("動画の番号を作れない: %w", "cannot make a video id: %w", err)
	}
	return hex.EncodeToString(raw), nil
}
