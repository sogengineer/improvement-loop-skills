import type { Board, ChangeResult, Pulls, SendResult, SteerResult, TalkReply } from "@/contract/loop-board.types";
import type { AlertPermission } from "@/domain/alert-permission";
import {
  actsForgotten,
  type Change,
  type Changes,
  changeReplied,
  changeSent,
  MERGE_KEY,
  mergeForgotten,
  modesForgotten,
} from "@/domain/changes";
import type { Language } from "@/domain/language";
import { type MakeAction, type MakeBoard, makeLeft, makeReduced, NO_MAKE } from "@/domain/make";
import { mergeables, picksKept } from "@/domain/merging";
import { type OpenDetail, openDetail, reopened, withDetail } from "@/domain/open-detail";
import type { BoardFetch, ConflictsFetch, ItemDetail, LoadKind, PollOutcome, PullsFetch } from "@/domain/poll-plan";
import { shownBoard, unsure } from "@/domain/pulls";
import { EMPTY_ROUTE, type Item, type Route, sameScope } from "@/domain/route";
import {
  type Draft,
  drafted,
  forgotten,
  haltKey,
  isHaltKey,
  itemKey,
  NOTHING_SENT,
  outdated,
  replied,
  type SendingState,
  type SendRequest,
  sent,
} from "@/domain/sending";
import { type Solving, type Trust, trustSeen } from "@/domain/solve";
import {
  type Addition,
  additionKey,
  addSent,
  addsForgotten,
  cancelForgotten,
  NOTHING_ADDED,
  type QueuedRequest,
  type SteerDraft,
  type SteeringState,
  targetKey,
} from "@/domain/steering";
import {
  type Desk,
  deskAdded,
  deskCarried,
  deskDrafted,
  draftSwapped,
  NOTHING_SAID,
  type TalkAsk,
  type TalkState,
  talkRenewed,
  talkReplied,
  talkSent,
  talkStopped,
  talkTyped,
} from "@/domain/talk";
import { NO_VIDEO, type VideoAction, type VideoBoard, videoReduced } from "@/domain/video";
import type { DoneGroup } from "@/domain/views/done.view";
import type { ColumnId } from "@/domain/views/kanban.view";
import type { MergeAskRow } from "@/domain/views/merge.view";
import { wantedItem } from "@/domain/wanted-item";

/** 新設: 結果を待っている、1本だけのマージ。before は送る前に見ていた組の番号（流用しない: 配る側の組は読み込み直しをまたぐ） */
type Watching = { readonly before: number | null; readonly item: Item };

/** 新設: 画面の状態の全部（流用しない） */
export type ScreenState = {
  readonly route: Route;
  readonly board: Board | null;
  readonly load: LoadKind;
  readonly detail: OpenDetail | null;
  readonly lastOkAt: number | null;
  readonly alerts: AlertPermission;
  readonly answering: boolean;
  readonly sending: SendingState;
  readonly unfolded: readonly (ColumnId | DoneGroup)[];
  readonly pulls: Pulls | null;
  readonly pullsLoad: LoadKind;
  readonly query: string;
  readonly filter: "all" | DoneGroup;
  readonly closed: readonly string[];
  readonly navOpen: boolean;
  readonly confirming: string | null;
  readonly lastItem: Item | null;
  readonly picked: readonly string[];
  readonly ask: readonly MergeAskRow[] | null;
  readonly changes: Changes;
  readonly closedNote: number | null;
  readonly modesOpen: boolean;
  readonly solving: Solving | null;
  readonly watching: Watching | null;
  readonly steering: SteeringState;
  readonly steerFrom: Route | null;
  readonly canceling: QueuedRequest | null;
  readonly talk: TalkState;
  readonly video: VideoBoard;
  readonly make: MakeBoard;
  readonly language: Language;
};

/** 新設: 追加の指定の操作だけ。reducer の分岐を分けるため（流用しない） */
type SteerAction =
  | { readonly type: "steerDrafted"; readonly key: string; readonly draft: SteerDraft }
  | { readonly type: "steerCarried"; readonly from: Item | null; readonly to: Item }
  | { readonly type: "addSent"; readonly addition: Addition }
  | { readonly type: "addReplied"; readonly addition: Addition; readonly result: SteerResult }
  | { readonly type: "cancelAsked"; readonly queued: QueuedRequest | null };

/** 新設: 会話の操作だけ。下書きと会話を組で移すので分ける（流用しない） */
type TalkAction =
  | { readonly type: "talkTyped"; readonly key: string; readonly input: string }
  | { readonly type: "talkSent"; readonly ask: TalkAsk }
  | { readonly type: "talkReplied"; readonly item: Item; readonly reply: TalkReply }
  | { readonly type: "talkStopped"; readonly key: string }
  | { readonly type: "draftSwapped"; readonly key: string }
  | { readonly type: "talkRenewed"; readonly key: string };

export type ScreenAction =
  | { readonly type: "routeChanged"; readonly route: Route }
  | { readonly type: "alertsChanged"; readonly permission: AlertPermission }
  | { readonly type: "languageChosen"; readonly language: Language }
  | { readonly type: "polled"; readonly outcome: PollOutcome; readonly at: number }
  | { readonly type: "detailed"; readonly detail: ItemDetail }
  | { readonly type: "pulled"; readonly fetched: PullsFetch }
  | { readonly type: "searched"; readonly query: string }
  | { readonly type: "filtered"; readonly filter: "all" | DoneGroup }
  | { readonly type: "unfolded"; readonly column: ColumnId | DoneGroup }
  | { readonly type: "folded"; readonly project: string; readonly closed: boolean }
  | { readonly type: "navOpened"; readonly open: boolean }
  | { readonly type: "drafted"; readonly key: string; readonly draft: Draft }
  | { readonly type: "confirm"; readonly turn: string | null }
  | { readonly type: "picked"; readonly keys: readonly string[]; readonly on: boolean }
  | { readonly type: "mergeAsked"; readonly rows: readonly MergeAskRow[] | null }
  | { readonly type: "changeSent"; readonly change: Change }
  | { readonly type: "changeReplied"; readonly change: Change; readonly result: ChangeResult }
  | { readonly type: "noteClosed"; readonly id: number }
  | { readonly type: "modesOpened"; readonly open: boolean }
  | { readonly type: "solveOpened"; readonly item: Item }
  | { readonly type: "conflictsRead"; readonly item: Item; readonly fetched: ConflictsFetch }
  | { readonly type: "trusted"; readonly resumes: boolean }
  | { readonly type: "solveClosed" }
  | SteerAction
  | TalkAction
  | VideoAction
  | MakeAction
  | { readonly type: "sent"; readonly loop: string; readonly request: SendRequest }
  | {
      readonly type: "replied";
      readonly loop: string;
      readonly request: SendRequest;
      readonly result: SendResult;
      readonly item?: string | undefined;
    };

export function initialState(
  route: Route = EMPTY_ROUTE,
  alerts: AlertPermission = "unsupported",
  answering = false,
  language: Language = "ja",
): ScreenState {
  return {
    route,
    board: null,
    load: "loading",
    detail: openDetail(wantedItem(null, route, null), route.view === "done"),
    lastOkAt: null,
    alerts,
    answering,
    sending: NOTHING_SENT,
    unfolded: [],
    pulls: null,
    pullsLoad: "loading",
    query: "",
    filter: "all",
    closed: [],
    navOpen: false,
    confirming: null,
    lastItem: null,
    picked: [],
    ask: null,
    changes: {},
    closedNote: null,
    modesOpen: false,
    solving: null,
    watching: null,
    steering: NOTHING_ADDED,
    steerFrom: null,
    canceling: null,
    talk: NOTHING_SAID,
    video: NO_VIDEO,
    make: NO_MAKE,
    language,
  };
}

/** 通信が届かない回は前のデータを残す。データがまだ無ければ届かないと出す */
function unreached(state: ScreenState): ScreenState {
  return state.board === null ? { ...state, load: "failed" } : state;
}

/** 止められると分かっている間だけ「ループを止める」の窓を残す。閉じずに隠すと、後で勝手に開く */
function confirmKept(confirming: string | null, board: Board | null): string | null {
  if (confirming === null || !isHaltKey(confirming)) {
    return confirming;
  }
  const open = board?.loops.some((l) => l.kind === "read" && l.runner.canHalt && haltKey(l.key) === confirming);
  return open === true ? confirming : null;
}

function fetched(state: ScreenState, result: BoardFetch, at: number): ScreenState {
  if (result.kind === "failed") {
    return unreached(state);
  }
  if (result.kind !== "ok") {
    return { ...state, board: null, load: result.kind, lastOkAt: at, confirming: confirmKept(state.confirming, null) };
  }
  const sending = outdated(state.sending, result.board);
  const confirming = confirmKept(state.confirming, result.board);
  const solving = trustSeen(state.solving, result.board);
  return { ...state, board: result.board, load: "ok", lastOkAt: at, sending, confirming, solving };
}

const keyOf = (item: Item | null): string | null => (item === null ? null : itemKey(item));

function detailed(state: ScreenState, detail: ItemDetail | null): ScreenState {
  const next = withDetail(state.detail, detail);
  return next === state.detail ? state : { ...state, detail: next };
}

/** 届かない回は前の物を残すが、コンフリクトなしとは言わない。版や形が違えば古い様子を見せない */
function pulled(state: ScreenState, fetched: PullsFetch): ScreenState {
  if (fetched.kind === "failed") {
    return { ...state, pulls: unsure(state.pulls), pullsLoad: "failed" };
  }
  return { ...state, pulls: fetched.kind === "ok" ? fetched.pulls : null, pullsLoad: fetched.kind };
}

/** 別の要求へ移ると確かめの窓を閉じ、前に出していた要求の失敗を忘れる */
function left(state: ScreenState, changed: boolean): Pick<ScreenState, "ask" | "changes"> {
  if (!changed) {
    return { ask: state.ask, changes: state.changes };
  }
  const shown = state.detail?.item;
  return { ask: null, changes: shown === undefined ? state.changes : actsForgotten(state.changes, shown) };
}

const solvingOf = (item: Item): Solving => ({ item, trust: "none", conflicts: { load: "reading" } });

/** 閉じた後や、別の要求を開いた後に返った読みは捨てる */
function conflictsRead(state: ScreenState, item: Item, fetched: ConflictsFetch): ScreenState {
  const { solving } = state;
  if (solving === null || itemKey(solving.item) !== itemKey(item)) {
    return state;
  }
  const conflicts: Solving["conflicts"] =
    fetched.kind === "ok" ? { load: "ok", data: fetched.conflicts } : { load: "failed" };
  return { ...state, solving: { ...solving, conflicts } };
}

const trusting = (solving: Solving | null, trust: Trust): Solving | null =>
  solving === null ? null : { ...solving, trust };

/** この窓から送った再開が通らなければ、もう一度任せられる形に戻して理由を出す */
function unasked(solving: Solving | null, loop: string, request: SendRequest, result: SendResult): Solving | null {
  const lost = request.kind === "restart" && result !== "recorded" && solving?.item.loop === loop;
  return lost && solving.trust === "resumed" ? trusting(solving, "failed") : solving;
}

/** 引き出しを移ると確認の窓と終わった番の覚えを外す。駅だけの移りでは、知らせを残す */
function moved(state: ScreenState, route: Route): ScreenState {
  const before = keyOf(state.route.item);
  const after = keyOf(route.item);
  const stayed = before !== null && before === after;
  return {
    ...state,
    ...left(state, before !== after),
    route,
    confirming: null,
    solving: before === after && state.route.view === route.view ? state.solving : null,
    lastItem: state.route.item ?? state.lastItem,
    make: before === after ? state.make : makeLeft(state.make),
    sending: stayed ? state.sending : forgotten(state.sending, state.board, before === after ? null : before),
  };
}

/** 追加の指定の画面の中で宛先を替える間は、開く前にいた所を保つ */
function steerMoved(state: ScreenState, route: Route): Pick<ScreenState, "steering" | "steerFrom" | "canceling"> {
  const inside = route.view === "steer";
  const entered = state.route.view === "steer" ? state.steerFrom : state.route;
  return {
    steering: addsForgotten(state.steering, inside ? targetKey(route.item) : null),
    steerFrom: inside ? entered : null,
    canceling: null,
  };
}

/** 下書きと会話の組を移す。何も替わらなければ同じ状態を返す */
function onDesk(state: ScreenState, move: (desk: Desk) => Desk): ScreenState {
  const desk: Desk = { steering: state.steering, talk: state.talk };
  const next = move(desk);
  return next === desk ? state : { ...state, ...next };
}

/** 取り消しが通ったら、その要求の窓だけを閉じる */
function added(state: ScreenState, addition: Addition, result: SteerResult): ScreenState {
  const desk = deskAdded({ steering: state.steering, talk: state.talk }, addition, result);
  const asked = state.canceling;
  const done =
    asked !== null &&
    result === "recorded" &&
    additionKey(addition) === additionKey({ kind: "cancel", loop: asked.loop, name: asked.name });
  return { ...state, ...desk, canceling: done ? null : asked };
}

function cancelAsked(state: ScreenState, queued: QueuedRequest | null): ScreenState {
  const closed = queued === null ? state.canceling : null;
  const steering = closed === null ? state.steering : cancelForgotten(state.steering, closed);
  return { ...state, steering, canceling: queued };
}

/** 範囲が替われば開いた列は忘れ、狭い幅で開いた一覧は閉じる。全部のループを持っているので、データは捨てない */
function routed(state: ScreenState, route: Route): ScreenState {
  const next = { ...moved(state, route), ...steerMoved(state, route) };
  return sameScope(state.route.scope, route.scope) ? next : { ...next, unfolded: [], navOpen: false, picked: [] };
}

const refolded = (closed: readonly string[], project: string, close: boolean): readonly string[] => [
  ...closed.filter((id) => id !== project),
  ...(close ? [project] : []),
];

const picking = (picked: readonly string[], keys: readonly string[], on: boolean): readonly string[] =>
  on ? [...new Set([...picked, ...keys])] : picked.filter((key) => !keys.includes(key));

/** 自分から開くのは、この画面で1本だけを始めたマージ。前の組の番号を覚え、前の結果と取り違えない */
function watchedFrom(state: ScreenState, change: Change): Watching | null {
  if (change.kind !== "merge") {
    return state.watching;
  }
  const [target, ...others] = change.targets;
  return target === undefined || others.length > 0
    ? null
    : { before: state.pulls?.merging?.id ?? null, item: target.item };
}

/** 開くかは URL の要求で決める（detail は閉じても残る）。返りの前は確かめの窓に重なるので開かない */
function watched(state: ScreenState): ScreenState {
  const { watching, pulls, route, changes } = state;
  const batch = pulls?.merging;
  const waits = changes[MERGE_KEY]?.kind === "sending";
  if (watching === null || batch == null || batch.id === watching.before || batch.endedAt === null || waits) {
    return state;
  }
  const key = itemKey(watching.item);
  const [only, ...others] = batch.items;
  const conflicted = others.length === 0 && only?.result === "conflict" && itemKey(only) === key;
  const open = conflicted && route.view === "done" && keyOf(route.item) === key;
  return { ...state, watching: null, solving: open ? solvingOf(watching.item) : state.solving };
}

/** マージが始まったら、窓を閉じて選択を外す。続きは配る側の merging から描く */
function answered(state: ScreenState, change: Change, result: ChangeResult): ScreenState {
  const changes = changeReplied(state.changes, change, result);
  if (change.kind !== "merge") {
    return { ...state, changes };
  }
  return result === "started" ? { ...state, changes, ask: null, picked: [] } : { ...state, changes, watching: null };
}

const moded = (state: ScreenState, open: boolean): ScreenState => ({
  ...state,
  modesOpen: open,
  changes: open ? state.changes : modesForgotten(state.changes),
});

/** 追加の指定の画面とカードの操作 */
function steered(state: ScreenState, action: SteerAction): ScreenState {
  switch (action.type) {
    case "steerDrafted":
      return onDesk(state, (desk) => deskDrafted(desk, action.key, action.draft));
    case "steerCarried":
      return onDesk(state, (desk) => deskCarried(desk, action.from, action.to));
    case "addSent":
      return { ...state, steering: addSent(state.steering, action.addition) };
    case "addReplied":
      return added(state, action.addition, action.result);
    case "cancelAsked":
      return cancelAsked(state, action.queued);
  }
}

/** 会話の操作 */
function talked(state: ScreenState, action: TalkAction): ScreenState {
  return onDesk(state, (desk) => {
    switch (action.type) {
      case "talkTyped":
        return talkTyped(desk, action.key, action.input);
      case "talkSent":
        return talkSent(desk, action.ask);
      case "talkReplied":
        return talkReplied(desk, action.item, action.reply);
      case "talkStopped":
        return talkStopped(desk, action.key);
      case "draftSwapped":
        return draftSwapped(desk, action.key);
      case "talkRenewed":
        return talkRenewed(desk, action.key);
    }
  });
}

/** 再生の知らせは何度も来るので、何も変わらなければ同じ状態を返す */
function videoed(state: ScreenState, action: VideoAction): ScreenState {
  const video = videoReduced(state.video, action);
  return video === state.video ? state : { ...state, video };
}

function applied(state: ScreenState, action: ScreenAction): ScreenState {
  switch (action.type) {
    case "routeChanged":
      return routed(state, action.route);
    case "alertsChanged":
      return { ...state, alerts: action.permission };
    case "languageChosen":
      return { ...state, language: action.language };
    case "polled":
      return detailed(fetched(state, action.outcome.fetched, action.at), action.outcome.detail);
    case "detailed":
      return detailed(state, action.detail);
    case "pulled":
      return pulled(state, action.fetched);
    case "searched":
      return { ...state, query: action.query };
    case "filtered":
      return { ...state, filter: action.filter };
    case "unfolded":
      return { ...state, unfolded: [...state.unfolded, action.column] };
    case "folded":
      return { ...state, closed: refolded(state.closed, action.project, action.closed) };
    case "navOpened":
      return { ...state, navOpen: action.open };
    case "drafted":
      return { ...state, sending: drafted(state.sending, action.key, action.draft) };
    case "confirm":
      return { ...state, confirming: action.turn };
    case "picked":
      return { ...state, picked: picking(state.picked, action.keys, action.on) };
    case "mergeAsked":
      return { ...state, ask: action.rows, changes: mergeForgotten(state.changes) };
    case "changeSent":
      return {
        ...state,
        changes: changeSent(state.changes, action.change),
        watching: watchedFrom(state, action.change),
      };
    case "changeReplied":
      return answered(state, action.change, action.result);
    case "noteClosed":
      return { ...state, closedNote: action.id };
    case "modesOpened":
      return moded(state, action.open);
    case "solveOpened":
      return { ...state, solving: solvingOf(action.item) };
    case "conflictsRead":
      return conflictsRead(state, action.item, action.fetched);
    case "trusted":
      return { ...state, solving: trusting(state.solving, action.resumes ? "resumed" : "waiting") };
    case "solveClosed":
      return { ...state, solving: null };
    case "steerDrafted":
    case "steerCarried":
    case "addSent":
    case "addReplied":
    case "cancelAsked":
      return steered(state, action);
    case "talkTyped":
    case "talkSent":
    case "talkReplied":
    case "talkStopped":
    case "draftSwapped":
    case "talkRenewed":
      return talked(state, action);
    case "videoSelected":
    case "videoAsked":
    case "videoReplied":
    case "videoHeard":
    case "videoPlayed":
    case "videoUnplayable":
    case "videoRemoveAsked":
    case "videoClosed":
      return videoed(state, action);
    case "makeHeard":
    case "makeAsked":
    case "makeReplied":
    case "makeEdited":
    case "makeDialog":
      return { ...state, make: makeReduced(state.make, action) };
    case "sent":
      return { ...state, sending: sent(state.sending, action.loop, action.request) };
    case "replied":
      return {
        ...state,
        sending: replied(state.sending, action.loop, action.request, action.result, action.item),
        solving: unasked(state.solving, action.loop, action.request, action.result),
      };
  }
}

/** どの操作の後でも、中身を出す要求が替われば開き直す。並びや GitHub の様子で替わることがあるため */
function reopen(state: ScreenState): ScreenState {
  const board =
    state.board === null ? null : shownBoard(state.board, state.sending.accepted, state.pulls, state.detail);
  const item = wantedItem(board, state.route, state.detail?.item ?? null);
  const detail = reopened(state.detail, item, state.route.view === "done");
  return detail === state.detail ? state : { ...state, detail };
}

/** 選べなくなった要求の選択は、どの操作の後でも外す。描くのと同じ板と中身で決める */
function repicked(state: ScreenState): ScreenState {
  if (state.picked.length === 0) {
    return state;
  }
  const { board, sending, pulls, detail } = state;
  const able =
    board === null ? new Map() : mergeables(shownBoard(board, sending.accepted, pulls, detail), pulls, detail);
  const picked = picksKept(state.picked, able);
  return picked === state.picked ? state : { ...state, picked };
}

/** 画面の状態の唯一の reducer。純粋な関数にして、全部の分岐をテストで通す */
export function screenReducer(state: ScreenState, action: ScreenAction): ScreenState {
  return repicked(watched(reopen(applied(state, action))));
}
