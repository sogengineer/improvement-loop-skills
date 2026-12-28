//declscope:namespace lock

package oslock

import "path/filepath"

// WHY: ランナーのロックの場所を、ランナー（取る側）と状態のコマンド（見る側）で1つにする。ずれると、動いているランナーを止まっていると見せる
func RunnerLock(loop string) string {
	return filepath.Join(loop, "go-runner", "runner.lock")
}
