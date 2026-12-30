import type {
  Board,
  FreeText,
  LoopBoard,
  MergeBatch,
  MergeResult,
  Pull,
  Pulls,
  Theme,
} from "@/contract/loop-board.types";
import { type Change, type MergeTarget, seenOf } from "@/domain/changes";
import { prRefs } from "@/domain/pr-ref";
import { ownPulls } from "@/domain/pulls";
import { formatRoute, type Scope } from "@/domain/route";
import { themeAt } from "@/domain/scope";
import { itemKey } from "@/domain/sending";

/** 新設: 確かめの窓の1行。開いた時の中身のまま持つ（流用しない: 一覧の行は読み直しで替わる） */
export type MergeAskRow = {
  readonly key: string;
  readonly target: MergeTarget;
  readonly title: FreeText;
  readonly prs: readonly { readonly repo: string | null; readonly number: number }[];
  readonly unapproved: boolean;
  readonly unchecked: boolean;
  readonly intoMain: boolean;
};

/** 新設: 残った要求の、理由の語ごとのまとまり（流用しない） */
export type MergeLeft = {
  readonly result: Exclude<MergeResult, "" | "merged">;
  readonly items: readonly { readonly key: string; readonly href: string; readonly prs: MergeAskRow["prs"] }[];
};

/** 新設: まとめてマージの進み具合と結果の知らせ。字は ui-labels が持つ（流用しない） */
export type MergeNote =
  | { readonly kind: "confirming"; readonly id: number; readonly total: number }
  | { readonly kind: "merging"; readonly id: number; readonly at: number; readonly total: number }
  | { readonly kind: "canceled"; readonly id: number }
  | { readonly kind: "done"; readonly id: number; readonly merged: number; readonly left: readonly MergeLeft[] };

export const numberedPrs = (loop: LoopBoard, theme: Theme): MergeAskRow["prs"] =>
  prRefs(loop, theme).map(({ repo, number }) => ({ repo, number }));

export function mergeAskRow(loop: LoopBoard, theme: Theme, pulls: readonly Pull[]): MergeAskRow {
  const item = { loop: loop.key, lane: theme.lane };
  const own = ownPulls(theme.prs, pulls);
  return {
    key: itemKey(item),
    target: { item, pulls: seenOf(own) },
    title: theme.title,
    prs: numberedPrs(loop, theme),
    unapproved: own.some((pull) => pull.approve?.state !== "approved"),
    unchecked: own.some((pull) => pull.checks === "none"),
    intoMain: own.every((pull) => pull.base === "main"),
  };
}

export const mergeOf = (rows: readonly MergeAskRow[]): Change => ({
  kind: "merge",
  targets: rows.map((row) => row.target),
});

/** 終わった組に結果の無い要求が残れば、送っていない扱いにして、数から落とさない */
function leftOf(board: Board, scope: Scope, items: MergeBatch["items"]): readonly MergeLeft[] {
  const groups = new Map<MergeLeft["result"], MergeLeft["items"]>();
  for (const { loop, lane, result } of items) {
    if (result !== "merged") {
      const item = { loop, lane };
      const held = themeAt(board, item);
      const word = result === "" ? "unsent" : result;
      const prs = held === null ? [] : numberedPrs(held.loop, held.theme);
      const one = { key: itemKey(item), href: formatRoute({ scope, view: "done", item }), prs };
      groups.set(word, [...(groups.get(word) ?? []), one]);
    }
  }
  return [...groups].map(([result, grouped]) => ({ result, items: grouped }));
}

function noteOf(board: Board, scope: Scope, batch: MergeBatch): MergeNote {
  const { id, phase, items } = batch;
  const total = items.length;
  switch (phase) {
    case "confirming":
      return { kind: phase, id, total };
    case "merging":
      return { kind: phase, id, at: Math.min(items.filter((one) => one.result !== "").length + 1, total), total };
    case "canceled":
      return { kind: phase, id };
    case "done": {
      const merged = items.filter((one) => one.result === "merged" || one.result === "elsewhere").length;
      return { kind: phase, id, merged, left: leftOf(board, scope, items) };
    }
  }
}

/** 閉じた知らせは出さない。動いている間は閉じられないので、閉じた番号を見ない */
export function mergeNote(board: Board, scope: Scope, pulls: Pulls | null, closed: number | null): MergeNote | null {
  const batch = pulls?.merging ?? null;
  if (batch === null || (batch.endedAt !== null && batch.id === closed)) {
    return null;
  }
  return noteOf(board, scope, batch);
}
