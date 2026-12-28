package sample

// WHY: 空の字を UTF-8 として読むと壊れる
func Encoding() int { return 1 }

// WHY: SHA-256 が変わると控えを使い回せない
func Hash() int { return 1 }

// WHY: 404 が返っても起こし直さない
func Status() int { return 1 }

// WHY: RFC 3339 で書かないと読めない
func Format() int { return 1 }

// WHY: ランナーが main-1 を2度起こさないようにする
func Lane() int { return 1 }

// WHY: 形の版1の記録は書き換えない
func RecordFormat() int { return 1 }

// WHY: 指摘1件ごとに1行にしないと数えが崩れる
func Count() int { return 1 }
