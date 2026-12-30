//declscope:core

package source

import (
	"github.com/sogengineer/improvement-loop-skills/internal/engine/infrastructure/clock"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
)

const pullKept = domain.Minute / 6

type pullCache[T any] map[int]*pullEntry[T]

type pullEntry[T any] struct {
	value  *T
	until  domain.Instant
	failed bool
	// WHY: 書いた後の値は、merged でも聞き直せるまで古いとみなす
	dirty bool
}

func (c pullCache[T]) expire(number int) {
	if e := c[number]; e != nil {
		e.dirty, e.until = true, 0
	}
}

// WHY: merged の PR はもう変わらないので、聞き直すと終わった物が増えるほど GitHub に聞く量が増える
func (c pullCache[T]) read(numbers []int, merged func(T) bool, stale func(T) T, ask func([]int) (map[int]T, bool)) (found []T, ok bool) {
	var open []int
	due := false
	for _, n := range numbers {
		e := c[n]
		if e != nil && e.value != nil && merged(*e.value) && !e.dirty {
			continue
		}
		open = append(open, n)
		due = due || e == nil || clock.Now() >= e.until
	}
	if due {
		c.fill(open, stale, ask)
	}
	found, ok = []T{}, true
	for _, n := range numbers {
		e := c[n]
		if e.failed || e.value == nil {
			ok = false
		}
		if e.value != nil {
			found = append(found, *e.value)
		}
	}
	return found, ok
}

func (c pullCache[T]) keep(number int, value T) {
	c[number] = &pullEntry[T]{value: &value, until: clock.Now() + domain.Instant(pullKept)}
}

// WHY: 聞けなかったときに前の値を消すと、GitHub が落ちている間は画面から PR が消える
func (c pullCache[T]) fill(numbers []int, stale func(T) T, ask func([]int) (map[int]T, bool)) {
	answers, answered := ask(numbers)
	until := clock.Now() + domain.Instant(pullKept)
	for _, n := range numbers {
		next := &pullEntry[T]{until: until, failed: !answered}
		if value, has := answers[n]; has {
			next.value = &value
		} else if old := c[n]; old != nil && old.value != nil && !answered {
			kept := stale(*old.value)
			next.value, next.dirty = &kept, old.dirty
		}
		c[n] = next
	}
}
