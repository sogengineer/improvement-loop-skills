//declscope:core

// WHY: 字で比べると、1 を 1.0 と書いただけの記載が base からの変化に数えられる
package ledger

import (
	"encoding/json"
	"reflect"
)

func sameValue(a, b any) bool {
	x, okA := a.(json.Number)
	y, okB := b.(json.Number)
	if okA && okB {
		fx, errA := x.Float64()
		fy, errB := y.Float64()
		return errA == nil && errB == nil && fx == fy
	}
	return reflect.DeepEqual(a, b)
}
