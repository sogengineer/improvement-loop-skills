package sample

func BlankWhy() {
	_ = save() // WHY: 見本の後始末で、失敗しても呼ぶ側の結果は変わらない
}
