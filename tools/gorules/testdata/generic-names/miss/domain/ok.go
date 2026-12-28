package domain

type Handler interface{ Handle() }

type Sync struct{}

func (Sync) Handle() {}

func SyncRecords() {}

func Decide(xs []int) int {
	decided := 0
	for _, x := range xs {
		decided += x
	}
	return decided
}
