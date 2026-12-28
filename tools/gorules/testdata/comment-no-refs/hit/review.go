package sample

// WHY: 空の名を返すと作業ディレクトリへ書く（独立レビューの指摘8）
func Finding() int { return 1 }

// WHY: 置き場を変えるだけで上限を避けられる（PR #133 の裏取りの指摘3）
func PullRequest() int { return 1 }

// WHY: 性質の台帳の P-CACHE-05 を名指し、同じ性質を確かめる
func Ledger() int { return 1 }

// WHY: 反例 D（Lean）: 木が分からなければ通さない
func Counterexample() int { return 1 }

// WHY: 受け入れの条件 AC-3 を満たすまで通さない
func Requirement() int { return 1 }

// WHY: 無い記録（1.15.30 の形）は1字も変えない
func Release() int { return 1 }
