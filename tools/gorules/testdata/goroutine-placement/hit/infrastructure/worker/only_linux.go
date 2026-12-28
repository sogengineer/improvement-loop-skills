package worker

import "sync"

func Spawn(f func()) {
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { f(); wg.Done() }()
	wg.Wait()
}
