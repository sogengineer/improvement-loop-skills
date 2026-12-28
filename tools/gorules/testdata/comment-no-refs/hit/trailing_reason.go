package sample

func NolintReason() int {
	return 4 //nolint:errcheck // WHY: 捨てても次の行で気づく（決定 V）
}

//declscope:ignore boundary // WHY: 層をまたがないと試せない（gorules-10）
func declscopeReason() int { return 5 }
