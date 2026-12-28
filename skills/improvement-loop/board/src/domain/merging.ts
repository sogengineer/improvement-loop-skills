import type { Board, LoopBoard, Pulls } from "@/contract/loop-board.types";
import { type MergeTarget, seenOf } from "@/domain/changes";
import type { OpenDetail } from "@/domain/open-detail";
import { ownPulls, type PullTable, pullState, pullTable } from "@/domain/pulls";
import { itemKey } from "@/domain/sending";

export const MERGE_LIMIT = 50;

/** まとめてマージが動いているか */
export const isMerging = (pulls: Pulls | null): boolean => pulls?.merging?.endedAt === null;

/** 一覧の字と同じ表と様子で決め、「マージできます」の行だけを選べるようにする */
function targetsOf(loop: LoopBoard, table: PullTable): readonly (readonly [string, MergeTarget])[] {
  return [...loop.themes, ...loop.past]
    .filter((theme) => theme.state === "awaiting_merge")
    .flatMap((theme) => {
      const item = { loop: loop.key, lane: theme.lane };
      const key = itemKey(item);
      const pulls = table.get(key) ?? [];
      return pullState(theme, pulls) === "ready"
        ? [[key, { item, pulls: seenOf(ownPulls(theme.prs, pulls)) }] as const]
        : [];
    });
}

/** 今マージしてよい要求。鍵は itemKey。ブラウザ版と、マージが動いている間は空 */
export function mergeables(
  board: Board,
  pulls: Pulls | null,
  open: OpenDetail | null,
): ReadonlyMap<string, MergeTarget> {
  if (pulls?.canMerge !== true || isMerging(pulls)) {
    return new Map();
  }
  const table = pullTable(pulls, open);
  return new Map(board.loops.flatMap((loop) => (loop.kind === "read" ? targetsOf(loop, table) : [])));
}

/** 選べなくなった要求の選択を外す。何も変わらなければ同じ物を返す */
export function picksKept(picked: readonly string[], able: ReadonlyMap<string, MergeTarget>): readonly string[] {
  const kept = picked.filter((key) => able.has(key)).slice(0, MERGE_LIMIT);
  return kept.length === picked.length ? picked : kept;
}
