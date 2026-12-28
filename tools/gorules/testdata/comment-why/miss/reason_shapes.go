package sample

// WHY: 試験の裏のプロセスを残さない。居なければ ESRCH
func EndsWithCode() int { return 2 }

// WHY: 残っても worktree の外の隠れた一時の場所
func NounTailWithCause() int { return 3 }

// WHY: 組の見分けに使うだけで、変異は読み込みの時点で JSON として読めた値
func NounTailOutsideTheList() int { return 4 }

// WHY: 上と同じ。入れ替えられなくても次の行で戻る
func BackReferenceWithReason() int { return 5 }

// WHY: 決まりの本文の写し。判定・文・終了コードを字のまま保つ
func CopyWithReason() int { return 6 }
