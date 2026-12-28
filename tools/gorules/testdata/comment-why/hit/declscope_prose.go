package sample

//declscope:shared // 説明を書いている
func Prose() int { return 1 }

//declscope:shared // WHY:
func EmptyDirectiveWhy() int { return 2 }

// 説明の行
//
//declscope:shared
func Explained() int { return 3 }
