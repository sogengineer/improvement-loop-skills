/** 新設: 画面を描く時の環境。now は OFFLINE のとき最後に取れた時点で止めた値（流用しない） */
export type ViewEnv = {
  readonly now: number;
  readonly offsetMinutes: number;
  readonly offline: boolean;
};
