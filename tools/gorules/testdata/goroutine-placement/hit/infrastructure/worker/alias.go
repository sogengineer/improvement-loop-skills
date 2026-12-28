package worker

import s "sync"

func AliasWait(wg *s.WaitGroup) { wg.Wait() }
