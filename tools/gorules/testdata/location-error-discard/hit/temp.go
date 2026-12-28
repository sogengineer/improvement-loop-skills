package sample

import "os"

func Temp() string {
	tmp, _ := os.MkdirTemp("", "mutant-") // WHY: 作れないときは下の読み書きが失敗する
	return tmp
}
