import type { Board, LoopBoard, SendResult, Theme, Turn } from "@/contract/loop-board.types";
import type { Item } from "@/domain/route";

/** 新設: 画面が送る操作。欄の名前は配る側の受ける中身と同じ（流用しない） */
export type SendRequest =
  | {
      readonly kind: "answer";
      readonly lane: string;
      readonly at: number;
      readonly question: string;
      readonly choice: string;
      readonly text: string;
    }
  | {
      readonly kind: "instruct";
      readonly instruction: "retry" | "abandon";
      readonly lane: string;
      readonly at: number;
    }
  | { readonly kind: "instruct"; readonly instruction: "halt"; readonly lane: string; readonly at?: never }
  | { readonly kind: "restart" };

/** 新設: 送っている間と、送れなかった後。at は番の時刻、item は送った引き出し（流用しない） */
export type Sending =
  | { readonly kind: "sending" }
  | {
      readonly kind: "failed";
      readonly result: Exclude<SendResult, "recorded">;
      readonly at?: number;
      readonly item?: string;
    };

/** 新設: 書きかけの答え。選んだ案と書いた字（流用しない） */
export type Draft = { readonly choice: string; readonly text: string };

/** 新設: 受け付けられた操作。記録が追いつくまで、番を「受け付けた」として見せる（流用しない） */
export type Accepted = { readonly item: string; readonly kind: "answer" | "retry" | "abandon" };

/** 新設: 送る様子と書きかけの答えの組（流用しない） */
export type SendingState = {
  readonly sends: Readonly<Record<string, Sending>>;
  readonly drafts: Readonly<Record<string, Draft>>;
  readonly accepted: Readonly<Record<string, Accepted>>;
};

export const HALT: SendRequest = { kind: "instruct", instruction: "halt", lane: "" };
export const RESTART: SendRequest = { kind: "restart" };

export const ANSWER_LIMIT = 2000;

const HALT_PREFIX = "halt:";

/** 「ループを止める」の確かめの窓の鍵。どのループの窓かを持ち、番の鍵とは頭の字で分かれる */
export const haltKey = (loop: string): string => `${HALT_PREFIX}${loop}`;

export const isHaltKey = (key: string): boolean => key.startsWith(HALT_PREFIX);

/** 引き出しを見分ける字。レーンの名はループをまたいで重なる */
export const itemKey = (item: Item): string => JSON.stringify([item.loop, item.lane]);

export const NOTHING_SENT: SendingState = { sends: {}, drafts: {}, accepted: {} };

/** 送る様子の鍵。同じ宛先の同じ操作は1つずつ */
export function sendKey(loop: string, request: SendRequest): string {
  const target = request.kind === "restart" ? "" : request.lane;
  const word = request.kind === "instruct" ? request.instruction : request.kind;
  return JSON.stringify([loop, word, target]);
}

/** 同じ番への答え・もう一度・やめるは、どれか1つが送り終わるまで次を送らないための鍵 */
export function flightKey(loop: string, request: SendRequest): string {
  return request.kind === "restart" || request.lane === ""
    ? sendKey(loop, request)
    : JSON.stringify([loop, request.lane]);
}

/** 番は宛先のレーンと起きた時刻で見分ける */
export function turnKey(loop: string, lane: string, at: number): string {
  return JSON.stringify([loop, lane, at]);
}

/** 書きかけの答えの鍵。問いは lane と id と起きた時刻の組で見分け、替われば別の下書きになる */
export function draftKey(loop: string, lane: string, question: string, at: number): string {
  return JSON.stringify([loop, lane, question, at]);
}

const only = <T>(
  record: Readonly<Record<string, T>>,
  keep: (name: string, value: T) => boolean,
): Readonly<Record<string, T>> => Object.fromEntries(Object.entries(record).filter(([k, v]) => keep(k, v)));

export function drafted(state: SendingState, key: string, draft: Draft): SendingState {
  return { ...state, drafts: { ...state.drafts, [key]: draft } };
}

const isLost = (send: Sending): boolean => send.kind === "failed" && send.result === "gone";

export function sent(state: SendingState, loop: string, request: SendRequest): SendingState {
  const sends = only(state.sends, (_, send) => !isLost(send));
  return { ...state, sends: { ...sends, [sendKey(loop, request)]: { kind: "sending" } } };
}

const turnAt = (request: SendRequest): number | undefined => (request.kind === "restart" ? undefined : request.at);

function accept(state: SendingState, loop: string, request: SendRequest, item?: string): SendingState["accepted"] {
  if (
    item === undefined ||
    request.kind === "restart" ||
    (request.kind === "instruct" && request.instruction === "halt")
  ) {
    return state.accepted;
  }
  const kind = request.kind === "answer" ? "answer" : request.instruction;
  return { ...state.accepted, [turnKey(loop, request.lane, request.at)]: { item, kind } };
}

/** 答えが記録できたら、その問いの下書きを外す */
function cleared(state: SendingState, loop: string, request: SendRequest): SendingState["drafts"] {
  if (request.kind !== "answer") {
    return state.drafts;
  }
  const head = JSON.stringify([loop, request.lane, request.question]).slice(0, -1);
  return only(state.drafts, (name) => !name.startsWith(`${head},`));
}

/** 記録できたら送る様子と下書きを消し、受け付けた番を覚える。送れなければ理由を残し、下書きはそのまま */
export function replied(
  state: SendingState,
  loop: string,
  request: SendRequest,
  result: SendResult,
  item?: string,
): SendingState {
  const key = sendKey(loop, request);
  if (result !== "recorded") {
    const at = turnAt(request);
    const failed: Sending = {
      kind: "failed",
      result,
      ...(at === undefined ? {} : { at }),
      ...(item === undefined ? {} : { item }),
    };
    return { ...state, sends: { ...state.sends, [key]: failed } };
  }
  return {
    sends: only(state.sends, (name) => name !== key),
    drafts: cleared(state, loop, request),
    accepted: accept(state, loop, request, item),
  };
}

const LOST_WORDS = ["answer", "retry", "abandon"] as const;

/** この引き出しから送って、記録されなかった操作。無ければ null */
export function unrecorded(state: SendingState, loop: string, item: string): "answer" | "instruct" | null {
  const keys = Object.entries(state.sends).flatMap(([key, send]) =>
    send.kind === "failed" && isLost(send) && send.item === item ? [key] : [],
  );
  const word = LOST_WORDS.find((w) => keys.some((key) => key.startsWith(`${JSON.stringify([loop, w]).slice(0, -1)},`)));
  if (word === undefined) {
    return null;
  }
  return word === "answer" ? "answer" : "instruct";
}

const allTurns = (loop: LoopBoard): readonly Turn[] => [
  ...loop.themes.flatMap((theme) => theme.turns),
  ...loop.roundTurns,
];

const readLoops = (board: Board): readonly LoopBoard[] =>
  board.loops.flatMap((loop) => (loop.kind === "read" ? [loop] : []));

/** 今の対応待ちに無い下書きを消す。読めなかったループの下書きは、読めるまで残す */
function answerable(drafts: SendingState["drafts"], loop: LoopBoard): SendingState["drafts"] {
  const ofLoop = `${JSON.stringify([loop.key]).slice(0, -1)},`;
  const asked = new Set(
    allTurns(loop).flatMap((t) => (t.kind === "question" ? [draftKey(loop.key, t.lane, t.question.id, t.at)] : [])),
  );
  const kept = only(drafts, (key) => !key.startsWith(ofLoop) || asked.has(key));
  return Object.keys(kept).length === Object.keys(drafts).length ? drafts : kept;
}

function unavailable(loop: LoopBoard): readonly string[] {
  const { canResume, canHalt } = loop.runner;
  return [...(canResume ? [] : [sendKey(loop.key, RESTART)]), ...(canHalt ? [] : [sendKey(loop.key, HALT)])];
}

/** 出せなくなった再開と停止の失敗と、終わった問いの下書きを忘れる。失敗は残すと次に押さずに出る */
export function outdated(state: SendingState, board: Board): SendingState {
  const loops = readLoops(board);
  const gone = new Set(loops.flatMap(unavailable));
  return {
    ...state,
    sends: only(state.sends, (key, send) => !(send.kind === "failed" && gone.has(key))),
    drafts: loops.reduce(answerable, state.drafts),
  };
}

/** 「記録していない」は離れた引き出しの分だけ忘れる。後から届いた分まで消すと、知らせずに終わる */
export function forgotten(state: SendingState, board: Board | null, left: string | null): SendingState {
  const loops = board === null ? [] : readLoops(board);
  const live = new Set(loops.flatMap((loop) => allTurns(loop).map((t) => turnKey(loop.key, t.lane, t.at))));
  return {
    ...state,
    sends: only(state.sends, (_, send) => !(isLost(send) && send.kind === "failed" && (send.item ?? left) === left)),
    accepted: only(state.accepted, (name) => live.has(name)),
  };
}

function overlaid(theme: Theme, waiting: (turn: Turn) => boolean): Theme {
  const turns = theme.turns.filter(waiting);
  if (turns.length === theme.turns.length) {
    return theme;
  }
  const answered = turns.length === 0 && (theme.state === "asking" || theme.state === "escalated");
  return { ...theme, turns, state: answered ? "received" : theme.state };
}

function accepting(loop: LoopBoard, accepted: SendingState["accepted"]): LoopBoard {
  const waiting = (turn: Turn): boolean => accepted[turnKey(loop.key, turn.lane, turn.at)] === undefined;
  const themes = loop.themes.map((theme) => overlaid(theme, waiting));
  const roundTurns = loop.roundTurns.filter(waiting);
  const gone = allTurns(loop).length - allTurns({ ...loop, themes, roundTurns }).length;
  return gone === 0 ? loop : { ...loop, themes, roundTurns, turns: loop.turns - gone };
}

/** 受け付けられた番は、記録が追いつくまで画面から外し、テーマは「受け付けた」にする */
export function withAccepted(board: Board, accepted: SendingState["accepted"]): Board {
  const loops = board.loops.map((loop) => (loop.kind === "read" ? accepting(loop, accepted) : loop));
  return loops.every((loop, i) => loop === board.loops[i]) ? board : { ...board, loops };
}
