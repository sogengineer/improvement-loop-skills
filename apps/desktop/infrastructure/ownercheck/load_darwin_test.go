//go:build darwin

//declscope:core

package ownercheck

import "testing"

// WHY: Ask は画面に確かめを出して人を待つので、試験からは呼ばず、用意だけを確かめる
func TestTheSystemPartsLoadWithoutAsking(t *testing.T) {
	a := shared()
	if a.loaded != nil || a.block.isa == 0 || a.block.invoke == 0 || a.block.descriptor != &a.shape {
		t.Fatalf("%v %+v", a.loaded, a.block)
	}
}
