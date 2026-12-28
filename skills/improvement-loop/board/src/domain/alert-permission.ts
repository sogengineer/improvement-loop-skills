/** 新設: ブラウザの通知の許可の状態。未決・許可・拒否・使えない。画面の状態と口の両方が読む（流用しない。決定 A） */
export type AlertPermission = "default" | "granted" | "denied" | "unsupported";
