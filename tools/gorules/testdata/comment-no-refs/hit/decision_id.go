package sample

// WHY: 指示は通す（gorules-10）
func Rule() int { return 1 }

// WHY: 本文は差し替えない（決定 publish-4）
func Publish() int { return 1 }

// WHY: 判定・文・終了コードを字のまま保つ（hookio-1）
func Hook() int { return 1 }

// WHY: 時間切れの後も待った（12/20 core-11）
func Loop() int { return 1 }
