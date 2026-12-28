//go:build unix

//declscope:core

package signal

import (
	"os"
	"syscall"
)

const (
	goSignal = 'g'
	signalFd = 3
	slotFd   = 4
)

// WHY: 3番の口が管のときだけ待つ。ランナーは合図の管を ExtraFiles の1つ目（3番）で渡す。合図の前に管が閉じれば ErrNoSignal
func Wait() (freeSlot func(), err error) {
	var st syscall.Stat_t
	if syscall.Fstat(signalFd, &st) != nil || st.Mode&syscall.S_IFMT != syscall.S_IFIFO {
		return func() {}, nil // WHY: ランナーを通さない起動の4番は親の物。外すと親のロックが外れる
	}
	syscall.CloseOnExec(slotFd) // WHY: 検査の残した孫へ渡ると、包みが終わっても空きが戻らない
	pipe := os.NewFile(signalFd, "runner-signal")
	got := make([]byte, 1)
	n, _ := pipe.Read(got) // WHY: 読めない・閉じた（EOF）はどちらも、ランナーが合図を送らずに居なくなった印
	_ = pipe.Close()       // WHY: 合図の管は読み終えたので閉じる。閉じる誤りは待ちの結果に響かない
	if n != 1 || got[0] != goSignal {
		return nil, ErrNoSignal
	}
	return func() {
		_ = syscall.Flock(slotFd, syscall.LOCK_UN) // WHY: 外せなくても、包みの終わりで OS が外す
	}, nil
}
