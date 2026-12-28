package worker

import . "sync"

func DotWait(n int) {
	var wg WaitGroup
	wg.Add(n)
	wg.Wait()
}
