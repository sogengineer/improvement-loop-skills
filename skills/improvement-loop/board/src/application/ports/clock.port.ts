/** 新設: 今の時刻・時差・待つ口。domain が時刻を自分で読まないように、ここから引数で渡す（流用しない） */
export type Clock = {
  readonly now: () => number;
  readonly offsetMinutes: () => number;
  readonly wait: (ms: number) => Promise<void>;
};
