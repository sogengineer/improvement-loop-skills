//go:build darwin

//declscope:core

package ownercheck

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	deviceOwner = 2
	globalFlag  = 1 << 28
)

// WHY: 動かない場所に置かないと、purego の NewBlock と同じく、写す間に中身が壊れて落ちる
type globalBlock struct {
	isa             uintptr
	flags, reserved int32
	invoke          uintptr
	descriptor      *[2]uintptr
}

type asker struct {
	mu      sync.Mutex
	block   globalBlock
	shape   [2]uintptr
	replies chan error
	loaded  error
}

// WHY: NewCallback は数に上限があり戻せないので、1回だけ作る。作った物は block が指し続ける
var shared = sync.OnceValue(newAsker)

func newAsker() *asker {
	a := &asker{replies: make(chan error, 1), shape: [2]uintptr{0, unsafe.Sizeof(globalBlock{})}}
	system, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	_, failed := purego.Dlopen("/System/Library/Frameworks/LocalAuthentication.framework/LocalAuthentication", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	var isa uintptr
	if err = errors.Join(err, failed); err == nil {
		isa, err = purego.Dlsym(system, "_NSConcreteGlobalBlock")
	}
	if err != nil {
		a.loaded = fmt.Errorf("本人確認を用意できない: %w", err)
		return a
	}
	invoke := purego.NewCallback(func(_ uintptr, ok uintptr, fail objc.ID) uintptr {
		a.replies <- reply(ok&0xff != 0, fail)
		return 0
	})
	a.block = globalBlock{isa: isa, flags: globalFlag, invoke: invoke, descriptor: &a.shape}
	return a
}

// WHY: BOOL は下の1バイトだけが決まる。上のビットを見ると、断られたのに通る
func reply(ok bool, fail objc.ID) error {
	if ok {
		return nil
	}
	why := ""
	if fail != 0 {
		why = objc.Send[string](fail.Send(objc.RegisterName("localizedDescription")), objc.RegisterName("UTF8String"))
	}
	return fmt.Errorf("本人確認が通らなかった: %s", why)
}

func Ask(ctx context.Context, reason string) error {
	a := shared()
	if a.loaded != nil {
		return a.loaded
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	// WHY: 自動で放す器はスレッドごとなので、作ってから放すまでスレッドを替えない
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))
	owner := objc.ID(objc.GetClass("LAContext")).Send(objc.RegisterName("new"))
	// WHY: nil への呼び出しは何もしないので、返事が来ず待ち続ける
	if owner == 0 {
		return errors.New("本人確認を用意できない: LAContext が無い")
	}
	defer owner.Send(objc.RegisterName("release"))
	text := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), reason)
	owner.Send(objc.RegisterName("evaluatePolicy:localizedReason:reply:"), deviceOwner, text, objc.ID(uintptr(unsafe.Pointer(&a.block))))
	select {
	case err := <-a.replies:
		return err
	case <-ctx.Done():
		// WHY: 取り下げないと、確かめの窓が残り、アプリのプロセスが終わらない。返事は取り下げても1回だけ来る
		owner.Send(objc.RegisterName("invalidate"))
		return <-a.replies
	}
}
