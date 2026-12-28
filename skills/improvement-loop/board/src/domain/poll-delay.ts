export const POLL_BASE_MS = 2000;
export const POLL_MAX_MS = 30000;
export const OFFLINE_AFTER_MS = 10000;

/** 取れない間は間合いを倍に延ばし、上限で止める（失敗の回数に対して減らない） */
export function nextPollDelay(failures: number): number {
  const steps = Math.min(Math.max(Math.floor(failures), 0), 8);
  return Math.min(POLL_BASE_MS * 2 ** steps, POLL_MAX_MS);
}

/** 最後に取れてから OFFLINE_AFTER_MS を過ぎたら OFFLINE。まだ一度も取れていなければ OFFLINE とは言わない */
export function isOffline(lastOkAt: number | null, now: number): boolean {
  return lastOkAt !== null && now - lastOkAt > OFFLINE_AFTER_MS;
}

const PULLS_DONE_MS = 20_000;
const PULLS_PROGRESS_MS = 60_000;

/** 新設: PR の様子を最後に読んだ時刻と、その時の画面（流用しない） */
export type PullsRead = { readonly at: number; readonly view: "done" | undefined };

/** 完了を開いている間は短い間合いで読み、進捗から移ったときはすぐ読む */
export function pullsDue(last: PullsRead | null, now: number, view: PullsRead["view"]): boolean {
  if (last === null || (view === "done" && last.view !== "done")) {
    return true;
  }
  return now - last.at >= (view === "done" ? PULLS_DONE_MS : PULLS_PROGRESS_MS);
}
