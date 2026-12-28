package sample

// WHY: env の値はここからだけ作る（決定 V）
func Mark() int { return 1 }

// WHY: 同じ入力で通った検査は前の結果を使う（決定 E2・AH）
func Marks() int { return 1 }

// WHY: 任意のコマンドは受けない（オーナー決定 12/19・12/20）
func Date() int { return 1 }
