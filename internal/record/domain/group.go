package domain

// WHY: 組の番号だけでは OS が番号を使い回したときに取り違えるので、始まりの時刻と対で持つ（仕様の Same）
type Group struct {
	pgid      int
	startedAt string
}

func NewGroup(pgid int, startedAt string) Group {
	return Group{pgid: pgid, startedAt: startedAt}
}

func (g Group) Pgid() int         { return g.pgid }
func (g Group) StartedAt() string { return g.startedAt }
