//go:build darwin

//declscope:core

package windowframe

import (
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

// WHY: Wails は窓を中央に作り、前の場所を覚えない。戻す前に名を付けると、中央の場所で上書きされる
func Restore(window unsafe.Pointer, name string) {
	own := objc.ID(uintptr(window))
	saved := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), name)
	own.Send(objc.RegisterName("setFrameUsingName:"), saved)
	own.Send(objc.RegisterName("setFrameAutosaveName:"), saved)
}
