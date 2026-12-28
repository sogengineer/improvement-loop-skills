package sample

// WHY: 番号とリースはランナーが付ける（契約 7.1 の Ticket）
func Contract() int { return 1 }

// WHY: 表の行を全部数える（段階3の設計書 8.4 と契約 6章）
func Design() int { return 1 }

// WHY: 返答の形は契約の文書 3.3 に合わせる
func Document() int { return 1 }

// WHY: 段階1の道に届かない
func Stage() int { return 1 }
