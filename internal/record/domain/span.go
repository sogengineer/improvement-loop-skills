//declscope:core

package domain

const Minute Span = 60 * 1000

const Hour = 60 * Minute

func (i Instant) Add(s Span) Instant {
	return i + Instant(s)
}

func (i Instant) Before(j Instant) bool {
	return i < j
}

// WHY: 時刻の差。後ろの時刻が前なら0にする（時計の戻りで合計が減らないように）
func (i Instant) Since(j Instant) Span {
	if i < j {
		return 0
	}
	return Span(i - j)
}
