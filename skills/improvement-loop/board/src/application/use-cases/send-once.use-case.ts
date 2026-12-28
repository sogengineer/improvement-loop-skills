/** 新設: 1回だけ送る手順に渡すもの。key が同じ間は次を送らない（流用しない） */
export type Once<R> = {
  readonly key: string;
  readonly sent: () => void;
  readonly send: () => Promise<R>;
  readonly reread: (result: R | "failed") => Promise<void>;
  readonly replied: (result: R | "failed") => void;
};

/** 返りは読み直した後で知らせる。先に知らせると、前の様子のボタンが一瞬もどる */
export function sendOnce<R>(inFlight: Set<string>, { key, sent, send, reread, replied }: Once<R>): void {
  if (inFlight.has(key)) {
    return;
  }
  inFlight.add(key);
  sent();
  send()
    .catch(() => "failed" as const)
    .then(async (result) => {
      await reread(result).finally(() => {
        inFlight.delete(key);
        replied(result);
      });
    })
    .catch(() => {
      inFlight.delete(key);
    });
}
