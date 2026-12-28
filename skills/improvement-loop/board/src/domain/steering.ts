import type { FreeText, SteerResult } from "@/contract/loop-board.types";
import { type Item, ROUND_LANE } from "@/domain/route";
import { itemKey } from "@/domain/sending";

const TITLE_LIMIT = 120;
const TEXT_LIMIT = 2000;
const BULLETS = /^(?:[-*](?:\s+|$)|\u30fb\s*)+/;

/** 新設: 追加の指定の下書き。criteria は1行に1つの条件の字のまま持つ（流用しない: Draft は問いへの答え） */
export type SteerDraft = { readonly title: string; readonly change: string; readonly criteria: string };

/** 新設: 追加の指定の画面とカードから送る操作（流用しない: SendRequest は番への返事） */
export type Addition =
  | { readonly kind: "steer"; readonly item: Item; readonly text: string }
  | { readonly kind: "request"; readonly loop: string; readonly title: string; readonly body: string }
  | { readonly kind: "cancel"; readonly loop: string; readonly name: string };

/** 新設: 通らなかった返り（流用しない: SendResult と語が違う） */
export type SteerFailure = Exclude<SteerResult, "recorded">;

/** 新設: 送る操作1つの様子（流用しない: Sending は番の時刻を持ち、届いた後は消える） */
export type Adding =
  | { readonly kind: "sending" | "added" }
  | { readonly kind: "failed"; readonly result: SteerFailure };

/** 新設: 下書きと送る様子の組（流用しない） */
export type SteeringState = {
  readonly drafts: Readonly<Record<string, SteerDraft>>;
  readonly adds: Readonly<Record<string, Adding>>;
};

/** 新設: 送る前に足りない物。over は超えた字数（流用しない） */
export type SteerLack =
  | { readonly kind: "target" | "empty" }
  | { readonly kind: "long"; readonly field: "title" | "text"; readonly over: number };

/** 新設: 取り消しの窓は、開いた時のこの値だけで描く（流用しない） */
export type QueuedRequest = { readonly loop: string; readonly name: string; readonly title: FreeText };

export const EMPTY_DRAFT: SteerDraft = { title: "", change: "", criteria: "" };

export const NOTHING_ADDED: SteeringState = { drafts: {}, adds: {} };

export const targetKey = (item: Item | null): string => (item === null ? "" : itemKey(item));

/** 下書きと送る様子の鍵。次の周へ送る要求は、次の周の宛先の鍵と同じ */
export function additionKey(addition: Addition): string {
  switch (addition.kind) {
    case "steer":
      return itemKey(addition.item);
    case "request":
      return itemKey({ loop: addition.loop, lane: ROUND_LANE });
    case "cancel":
      return JSON.stringify(["cancel", addition.loop, addition.name]);
  }
}

/** 欄の字を条件1つずつに分ける。頭の箇条の字は取り、二重にしない */
export const conditionsOf = (criteria: string): readonly string[] =>
  criteria.split("\n").flatMap((line) => {
    const condition = line.trim().replace(BULLETS, "").trim();
    return condition === "" ? [] : [condition];
  });

/** 送る字を組む。heading は画面が渡す */
export function steerText(draft: SteerDraft, heading: string): string {
  const lines = conditionsOf(draft.criteria).map((condition) => `- ${condition}`);
  const list = lines.length === 0 ? "" : [`${heading}:`, ...lines].join("\n");
  return [draft.change.trim(), list].filter((part) => part !== "").join("\n\n");
}

/** 配る側は符号位置で数える。length で数えると絵文字で食い違う */
const overOf = (text: string, limit: number): number => Math.max(0, [...text].length - limit);

function longOf(round: boolean, title: string, text: string): SteerLack | null {
  const titleOver = round ? overOf(title, TITLE_LIMIT) : 0;
  if (titleOver > 0) {
    return { kind: "long", field: "title", over: titleOver };
  }
  const over = overOf(text, TEXT_LIMIT);
  return over > 0 ? { kind: "long", field: "text", over } : null;
}

export function lackOf(item: Item | null, draft: SteerDraft, text: string): SteerLack | null {
  if (item === null) {
    return { kind: "target" };
  }
  const round = item.lane === ROUND_LANE;
  const title = draft.title.trim();
  if ((round ? title : text) === "") {
    return { kind: "empty" };
  }
  return longOf(round, title, text);
}

export function additionOf(item: Item, draft: SteerDraft, text: string): Addition {
  return item.lane === ROUND_LANE
    ? { kind: "request", loop: item.loop, title: draft.title.trim(), body: text }
    : { kind: "steer", item, text };
}

export const only = <T>(
  record: Readonly<Record<string, T>>,
  keep: (name: string, value: T) => boolean,
): Readonly<Record<string, T>> => Object.fromEntries(Object.entries(record).filter(([k, v]) => keep(k, v)));

export const isSending = (state: SteeringState, key: string): boolean => state.adds[key]?.kind === "sending";

/** 送っている間に書いた字は、届いたときの下書きの消去で一緒に消えるので、受けない */
export function steerDrafted(state: SteeringState, key: string, draft: SteerDraft): SteeringState {
  if (isSending(state, key)) {
    return state;
  }
  return { drafts: { ...state.drafts, [key]: draft }, adds: only(state.adds, (name) => name !== key) };
}

const isBlank = (draft: SteerDraft): boolean => `${draft.title}${draft.change}${draft.criteria}`.trim() === "";

/** 書きかけのある宛先の鍵。空白だけの下書きは数えない */
export const draftedKeys = ({ drafts }: SteeringState): readonly string[] =>
  Object.entries(drafts).flatMap(([key, draft]) => (isBlank(draft) ? [] : [key]));

/** 題は欄のある次の周どうしでだけ移す。ほかへ移すと、見えないまま送った後に消える */
const titled = (from: Item | null, to: Item): boolean => from?.lane === ROUND_LANE && to.lane === ROUND_LANE;

const carriedPart = (draft: SteerDraft, from: Item | null, to: Item): SteerDraft =>
  titled(from, to) ? draft : { ...draft, title: "" };

const draftOf = (state: SteeringState, key: string): SteerDraft => state.drafts[key] ?? EMPTY_DRAFT;

/** 行き先の書きかけと送っている物を壊さないときだけ移せる。下書きと会話で同じ判断にする */
function isCarriable(state: SteeringState, from: Item | null, to: Item): boolean {
  const [source, target] = [targetKey(from), targetKey(to)];
  const taken = !isBlank(carriedPart(draftOf(state, target), from, to));
  return !(taken || isSending(state, source) || isSending(state, target));
}

function draftsCarried(state: SteeringState, from: Item | null, to: Item): SteeringState["drafts"] {
  const [source, target] = [targetKey(from), targetKey(to)];
  const [old, there] = [draftOf(state, source), draftOf(state, target)];
  if (isBlank(carriedPart(old, from, to))) {
    return state.drafts;
  }
  const kept = titled(from, to);
  const left = kept ? EMPTY_DRAFT : { ...EMPTY_DRAFT, title: old.title };
  const drafts = { ...state.drafts, [source]: left, [target]: { ...old, title: kept ? old.title : there.title } };
  return only(drafts, (name, draft) => name !== source || !isBlank(draft));
}

/** 宛先を替えたら書いた字を移す。along は会話が一緒に移るときで、下書きが無くても行き先の様子を消す */
export function steerCarried(state: SteeringState, from: Item | null, to: Item, along = false): SteeringState {
  if (!isCarriable(state, from, to)) {
    return state;
  }
  const drafts = draftsCarried(state, from, to);
  if (drafts === state.drafts && !along) {
    return state;
  }
  return { drafts, adds: only(state.adds, (name) => name !== targetKey(to)) };
}

export function addSent(state: SteeringState, addition: Addition): SteeringState {
  return { ...state, adds: { ...state.adds, [additionKey(addition)]: { kind: "sending" } } };
}

/** 下書きを消すのは届いたと分かったときだけ */
export function addReplied(state: SteeringState, addition: Addition, result: SteerResult): SteeringState {
  const key = additionKey(addition);
  if (result !== "recorded") {
    return { ...state, adds: { ...state.adds, [key]: { kind: "failed", result } } };
  }
  if (addition.kind === "cancel") {
    return { ...state, adds: only(state.adds, (name) => name !== key) };
  }
  return { drafts: only(state.drafts, (name) => name !== key), adds: { ...state.adds, [key]: { kind: "added" } } };
}

/** 送っている物を忘れると二重に送れるので、残す */
export function addsForgotten(state: SteeringState, key: string | null): SteeringState {
  return { ...state, adds: only(state.adds, (name, adding) => adding.kind === "sending" || name === key) };
}

/** 取り消しの窓を閉じたら、その失敗を次に開いたときへ持ち越さない */
export function cancelForgotten(state: SteeringState, queued: QueuedRequest): SteeringState {
  const key = additionKey({ kind: "cancel", loop: queued.loop, name: queued.name });
  return { ...state, adds: only(state.adds, (name, adding) => name !== key || adding.kind === "sending") };
}
