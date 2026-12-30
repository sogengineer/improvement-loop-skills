import type { LoopBoard, Pull, Theme } from "@/contract/loop-board.types";
import {
  actKey,
  type Change,
  type ChangeFailure,
  type Changing,
  type PullAct,
  type SeenPull,
  seenOf,
} from "@/domain/changes";
import { type Moment, momentOf } from "@/domain/durations";
import { isMerging } from "@/domain/merging";
import type { OpenDetail } from "@/domain/open-detail";
import { askedOf, heardDetail, numberedCount, ownPulls, type PullState, pullState } from "@/domain/pulls";
import type { Item } from "@/domain/route";
import { itemKey } from "@/domain/sending";
import { type MergeAskRow, mergeAskRow } from "@/domain/views/merge.view";
import type { PullLook } from "@/domain/views/pull.view";

/** 新設: 押せない理由。字は ui-labels が持つ（流用しない） */
export type ActWhy =
  | "conflict"
  | "failed"
  | "merging"
  | "checking"
  | "draft"
  | "draftUnapproved"
  | "waiting"
  | "unheard"
  | "unseen"
  | "unread"
  | "closed"
  | "queue"
  | "unapproved"
  | "changed"
  | "inBatch"
  | "otherBatch";

/** 新設: 中身の Approve・マージ・draft のボタン（流用しない） */
export type PullActs = {
  readonly item: Item;
  readonly pulls: readonly SeenPull[];
  readonly approve: { readonly act: "approve" | "withdraw"; readonly undrafts: boolean; readonly enabled: boolean };
  readonly draft: { readonly act: "ready" | "draft"; readonly enabled: boolean };
  readonly merge: { readonly row: MergeAskRow; readonly enabled: boolean };
  readonly main: "approve" | "merge" | null;
  readonly why: ActWhy | null;
  readonly sending: PullAct | null;
  readonly failed: ChangeFailure | null;
};

export const approveChange = ({ item, pulls, approve }: PullActs): Change => ({
  kind: "act",
  item,
  act: approve.act,
  pulls,
});
export const draftChange = ({ item, pulls, draft }: PullActs): Change => ({ kind: "act", item, act: draft.act, pulls });

/** 新設: 要求の PR を合わせた Approve の様子（流用しない: PR 1つの approve とは合わせ方がある） */
export type ApproveFact = {
  readonly state: "approved" | "changed" | "none";
  readonly needed: boolean;
  readonly at: Moment | null;
};

/** 新設: 中身のうち、書く操作に関わる欄（流用しない） */
export type PullActing = { readonly acts: PullActs | "appOnly" | null; readonly approve: ApproveFact | null };

/** 新設: ボタンを決める間だけ使う値。pulls は様子が全部そろうまで空。lost は最後の読みが届かなかったか（流用しない） */
type Basis = {
  readonly loop: LoopBoard;
  readonly theme: Theme;
  readonly item: Item;
  readonly pulls: readonly Pull[];
  readonly read: boolean;
  readonly lost: boolean;
  readonly shown: readonly Pull[];
};

/** 読めた中身は一覧の字と同じ表の値で見る。届かない回の残りは古いので、一覧の値で字だけを出す */
function basisOf(
  held: { readonly loop: LoopBoard; readonly theme: Theme },
  open: OpenDetail,
  look: PullLook,
  shown: readonly Pull[],
): Basis {
  const { prs } = held.theme;
  const count = numberedCount(prs);
  const read = ownPulls(prs, heardDetail(open)?.pulls ?? []).length === count;
  const lost = !read && (open.pulls?.load ?? "loading") !== "loading";
  const key = itemKey(open.item);
  const listed = (look.pulls?.pulls ?? []).filter((pull) => itemKey(pull) === key);
  const pulls = ownPulls(prs, read ? shown : listed);
  return { ...held, item: open.item, pulls: pulls.length === count ? pulls : [], read, lost, shown };
}

function stateOf(pulls: readonly Pull[]): ApproveFact["state"] {
  const states = pulls.map((pull) => pull.approve?.state);
  if (states.includes("changed")) {
    return "changed";
  }
  return states.length > 0 && states.every((state) => state === "approved") ? "approved" : "none";
}

function factOf(pulls: readonly Pull[], look: PullLook): ApproveFact {
  const state = stateOf(pulls);
  const times = pulls.flatMap((pull) => pull.approve?.at ?? []);
  return {
    state,
    needed: pulls.some((pull) => pull.approve?.needed === true),
    at: state === "approved" && times.length > 0 ? momentOf(Math.max(...times), look.now, look.offset) : null,
  };
}

/** 終わった要求では、効いていた Approve だけを事実として残す */
function shownFact(basis: Basis, look: PullLook): ApproveFact | null {
  if (basis.pulls.length === 0 || look.pulls?.canMerge !== true) {
    return null;
  }
  const fact = factOf(basis.pulls, look);
  const ended = basis.theme.state === "merged" || basis.theme.state === "abandoned";
  return ended && fact.state !== "approved" ? null : fact;
}

/** 新設: 理由と主のボタンを決める値（流用しない） */
type Facing = {
  readonly state: PullState;
  readonly fact: ApproveFact;
  readonly pulls: readonly Pull[];
  readonly inBatch: boolean;
  readonly merging: boolean;
  readonly lost: boolean;
};

const owes = (fact: ApproveFact): boolean => fact.needed && fact.state !== "approved";

const WHY_OF: Readonly<Record<PullState, ActWhy | null>> = {
  conflict: "conflict",
  failed: "failed",
  merging: "merging",
  checking: "checking",
  draft: "draft",
  unheard: "unheard",
  asking: "waiting",
  waiting: "waiting",
  unapproved: "unapproved",
  ready: null,
  merged: null,
  abandoned: null,
};

/** 一覧の字と理由が食い違わないように、同じ様子の語から決める。中身が届かない間は3つとも押せないので、先に言う */
function whyOf({ state, fact, pulls, inBatch, merging, lost }: Facing): ActWhy | null {
  if (inBatch) {
    return "inBatch";
  }
  if (lost && state !== "conflict") {
    return "unseen";
  }
  const closed = pulls.some((pull) => pull.state !== "open");
  const unread = pulls.some((pull) => pull.checks === "unknown");
  const queued = pulls.some((pull) => pull.blocked === "queue");
  const unsettled = state === "waiting" || state === "asking" || state === "unheard";
  const rows: readonly (readonly [boolean, ActWhy])[] = [
    [queued, "queue"],
    [state === "draft" && owes(fact), "draftUnapproved"],
    [unsettled && closed, "closed"],
    [state === "unheard" && unread, "unread"],
    [state === "unapproved" && fact.state === "changed", "changed"],
    [state === "ready" && merging, "otherBatch"],
  ];
  return rows.find(([hit]) => hit)?.[1] ?? WHY_OF[state];
}

function mainOf({ state, fact }: Facing): PullActs["main"] {
  if (state === "ready") {
    return "merge";
  }
  return owes(fact) && state !== "conflict" ? "approve" : null;
}

const failureOf = (changing: Changing | undefined, acts: readonly PullAct[]): ChangeFailure | null =>
  changing?.kind === "failed" && changing.act !== null && acts.includes(changing.act) ? changing.result : null;

function actsOf({ loop, theme, item, pulls, read, lost, shown }: Basis, look: PullLook): PullActs {
  const key = itemKey(item);
  const batch = look.pulls?.merging?.items ?? [];
  const merging = isMerging(look.pulls);
  const facing: Facing = {
    state: pullState(theme, shown, askedOf(look, loop.repo.id)),
    fact: factOf(pulls, look),
    pulls,
    inBatch: merging && batch.some((one) => itemKey(one) === key),
    merging,
    lost,
  };
  const changing = look.changes[actKey(item)];
  const idle = read && changing?.kind !== "sending";
  const free = idle && !facing.inBatch && pulls.every((pull) => pull.state === "open");
  const drafted = pulls.length === 0 ? facing.state === "draft" : pulls.some((pull) => pull.draft);
  const approve = facing.fact.state === "approved" ? "withdraw" : "approve";
  const draft = drafted ? "ready" : "draft";
  const approvable = facing.state !== "conflict" && !(drafted && !facing.fact.needed);
  return {
    item,
    pulls: seenOf(pulls),
    approve: {
      act: approve,
      undrafts: approve === "approve" && drafted,
      enabled: free && (approve === "withdraw" || approvable),
    },
    draft: { act: draft, enabled: free },
    merge: { row: mergeAskRow(loop, theme, pulls), enabled: idle && facing.state === "ready" && !merging },
    main: mainOf(facing),
    why: whyOf(facing),
    sending: changing?.kind === "sending" ? changing.act : null,
    failed: failureOf(changing, [approve, draft]),
  };
}

/** 様子が足りない間も、押せない形で出す。消すと、押せない理由も一緒に消える */
function buttonsOf(theme: Theme, basis: Basis, look: PullLook): PullActing["acts"] {
  if (theme.state !== "awaiting_merge" || numberedCount(theme.prs) === 0 || look.pulls === null) {
    return null;
  }
  return look.pulls.canMerge ? actsOf(basis, look) : "appOnly";
}

export function pullActing(
  held: { readonly loop: LoopBoard; readonly theme: Theme },
  open: OpenDetail,
  look: PullLook,
  shown: readonly Pull[],
): PullActing {
  const basis = basisOf(held, open, look, shown);
  return { acts: buttonsOf(held.theme, basis, look), approve: shownFact(basis, look) };
}
