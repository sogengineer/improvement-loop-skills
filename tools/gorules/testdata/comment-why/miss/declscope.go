//declscope:core
//declscope:shared

package sample

//declscope:shared
func Shared() int { return 1 }

// WHY: 試験からだけ使う
//
//declscope:shared(test)
func fixture() int { return 2 }

//declscope:ignore boundary,qualify // WHY: 見本の理由
func ignored() int { return fixture() }

//declscope:private
var billingRate = 3

// WHY: gofmt が WHY: と指示の間に空の行を入れる
//
//declscope:shared
func formatted() int { return billingRate }
