import type { LoopBoard } from "@/contract/loop-board.types";
import type { PollOutcome } from "@/domain/poll-plan";
import { type LoopTitle, loopTitle } from "@/domain/views/loop-title.view";

/** 新設: ループの key ごとの、前に読めた番。読み直しをまたぐ差を出すため、poll-plan とは別に持つ（流用しない） */
export type ArrivalTracker = Readonly<Record<string, readonly string[]>>;

/** 新設: 1つのループに新しく来た番（流用しない） */
export type Fresh = { readonly loop: string; readonly title: LoopTitle; readonly keys: readonly string[] };

export const NO_TRACKER: ArrivalTracker = {};

export const ALERTED_KEEP = 200;

const STOPPED = "stopped";

/** 番は宛先のレーンと起きた時刻で見分ける。停止の鍵に合図の時刻を入れると、読むたびに知らせ直す */
export function turnKeys(loop: LoopBoard): readonly string[] {
  const turns = [...loop.themes.flatMap((theme) => theme.turns), ...loop.roundTurns];
  const stopped = loop.runner.canResume ? [STOPPED] : [];
  return [...turns.map((turn) => `${turn.lane}@${String(turn.at)}`), ...stopped];
}

/** 初めて見たループは覚えるだけ。読めない・一覧から消えたループは、前の覚えを残す */
export function turnArrivals(
  tracker: ArrivalTracker,
  outcome: PollOutcome,
  alerted: (loop: string) => readonly string[],
  offset: number,
): { readonly tracker: ArrivalTracker; readonly fresh: readonly Fresh[] } {
  const fetched = outcome.fetched;
  if (fetched.kind !== "ok") {
    return { tracker, fresh: [] };
  }
  const loops = fetched.board.loops.flatMap((loop) => (loop.kind === "read" ? [loop] : []));
  const fresh = loops.flatMap((loop): Fresh[] => {
    const seen = tracker[loop.key];
    if (seen === undefined) {
      return [];
    }
    const known = new Set([...seen, ...alerted(loop.key)]);
    const keys = turnKeys(loop).filter((key) => !known.has(key));
    return keys.length === 0 ? [] : [{ loop: loop.key, title: loopTitle(loop, offset), keys }];
  });
  const read = Object.fromEntries(loops.map((loop) => [loop.key, turnKeys(loop)]));
  return { tracker: { ...tracker, ...read }, fresh };
}

/** 知らせた番の控え。停止の鍵を残すと、次の停止を知らせなくなる */
export function alertedAfter(before: readonly string[], fresh: Fresh): readonly string[] {
  const added = fresh.keys.filter((key) => key !== STOPPED && !before.includes(key));
  return [...before, ...added].slice(-ALERTED_KEEP);
}

/** 通知の tag。同じ番なら同じ字にして、2つのタブが同時に出しても OS 側で1つに置き換わるようにする */
export function alertTag(loop: string, keys: readonly string[]): string {
  return `loop-board:${loop}:${keys.join(",")}`;
}
