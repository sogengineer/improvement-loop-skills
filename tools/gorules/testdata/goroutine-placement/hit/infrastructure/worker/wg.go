package worker

import "sync"

func Wait(wg *sync.WaitGroup) { wg.Wait() }
