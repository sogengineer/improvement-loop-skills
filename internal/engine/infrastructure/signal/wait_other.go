//go:build !unix

//declscope:core

package signal

func Wait() (freeSlot func(), err error) {
	return func() {}, nil
}
