import type { ApproveMode, ChangeResult, Pull } from "@/contract/loop-board.types";
import type { Item } from "@/domain/route";
import { itemKey } from "@/domain/sending";

/** 新設: 画面で見た PR。配る側は知らない欄を断るので4つだけ（流用しない: Pull は様子まで持つ） */
export type SeenPull = { readonly repo: string; readonly number: number; readonly base: string; readonly head: string };

/** 新設: 要求1つの PR への操作（流用しない: 番への返事の instruction とは語が違う） */
export type PullAct = "approve" | "withdraw" | "ready" | "draft";

/** 新設: まとめてマージの要求1つ分（流用しない: Item は見た PR を持たない） */
export type MergeTarget = { readonly item: Item; readonly pulls: readonly SeenPull[] };

/** 新設: GitHub と設定への書く操作（流用しない: SendRequest は番への返事で、宛先も返りの語も記録の場所も違う） */
export type Change =
  | { readonly kind: "act"; readonly item: Item; readonly act: PullAct; readonly pulls: readonly SeenPull[] }
  | { readonly kind: "merge"; readonly targets: readonly MergeTarget[] }
  | { readonly kind: "mode"; readonly repo: string; readonly approve: ApproveMode };

/** 新設: 通らなかった返り（流用しない: SendResult と語が違う） */
export type ChangeFailure = Exclude<ChangeResult, "recorded" | "started">;

/** 新設: 書く操作1つの、送っている間と送れなかった後（流用しない: Sending は番の時刻と引き出しを持つ） */
export type Changing =
  | { readonly kind: "sending"; readonly act: PullAct | null }
  | { readonly kind: "failed"; readonly act: PullAct | null; readonly result: ChangeFailure };

/** 新設: 書く操作の様子。鍵は changeKey（流用しない） */
export type Changes = Readonly<Record<string, Changing>>;

export const seenOf = (pulls: readonly Pull[]): readonly SeenPull[] =>
  pulls.map(({ repo, number, base, head }) => ({ repo, number, base, head }));

/** 要求の操作は、種類によらず1つずつ */
export const actKey = (item: Item): string => JSON.stringify(["act", itemKey(item)]);

export const MERGE_KEY = JSON.stringify(["merge"]);

export const modeKey = (repo: string): string => JSON.stringify(["mode", repo]);

export function changeKey(change: Change): string {
  switch (change.kind) {
    case "act":
      return actKey(change.item);
    case "merge":
      return MERGE_KEY;
    case "mode":
      return modeKey(change.repo);
  }
}

const actOf = (change: Change): PullAct | null => (change.kind === "act" ? change.act : null);

export function changeSent(changes: Changes, change: Change): Changes {
  return { ...changes, [changeKey(change)]: { kind: "sending", act: actOf(change) } };
}

const without = (changes: Changes, drop: (key: string, changing: Changing) => boolean): Changes =>
  Object.fromEntries(Object.entries(changes).filter(([key, changing]) => !drop(key, changing)));

/** 通れば消し、通らなければ理由を残す */
export function changeReplied(changes: Changes, change: Change, result: ChangeResult): Changes {
  const key = changeKey(change);
  if (result === "recorded" || result === "started") {
    return without(changes, (name) => name === key);
  }
  return { ...changes, [key]: { kind: "failed", act: actOf(change), result } };
}

/** 失敗だけを忘れる。送っている物を消すと、二重に押せる */
const forgotten = (changes: Changes, wanted: (key: string) => boolean): Changes =>
  without(changes, (key, changing) => changing.kind === "failed" && wanted(key));

export const actsForgotten = (changes: Changes, item: Item): Changes =>
  forgotten(changes, (key) => key === actKey(item));

export const mergeForgotten = (changes: Changes): Changes => forgotten(changes, (key) => key === MERGE_KEY);

export const modesForgotten = (changes: Changes): Changes =>
  forgotten(changes, (key) => key.startsWith(`${JSON.stringify(["mode"]).slice(0, -1)},`));
