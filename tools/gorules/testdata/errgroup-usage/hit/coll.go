package sample

import "golang.org/x/sync/errgroup"

func RunColl(jobs []func() error) {
	gs := map[string]*errgroup.Group{"a": new(errgroup.Group)}
	for _, job := range jobs {
		gs["a"].Go(job)
	}
}

type collPool struct {
	groups []*errgroup.Group
}

func (p *collPool) addJob(job func() error) { p.groups[0].Go(job) }
