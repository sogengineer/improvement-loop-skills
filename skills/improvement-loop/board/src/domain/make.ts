import type {
  FreeText,
  Make,
  MakeFault,
  MakeNeed,
  MakeOrder,
  MakeRefusal,
  MakeReply,
  MakeVoice,
} from "@/contract/loop-board.types";
import type { OrderEdits } from "@/domain/make-order";
import type { Item } from "@/domain/route";
import { type VideoAsk, videoKey } from "@/domain/video";

/** 新設: 解説動画を作る口へ出す操作。VideoAsk は付ける手順なので分ける（流用しない） */
export type MakeAsk = { readonly item: Item } & (
  | { readonly act: "ask"; readonly number: number; readonly order: MakeOrder }
  | { readonly act: "remake"; readonly number: number; readonly id: string; readonly order: MakeOrder }
  | { readonly act: "continue"; readonly number: number; readonly id: string }
  | { readonly act: "stop"; readonly id: string; readonly follow?: VideoAsk }
  | { readonly act: "drop"; readonly id: string }
  | { readonly act: "voices" }
  | { readonly act: "sample"; readonly speaker: string; readonly speed: number }
);

/** 新設: 送った結果のうち、画面に残して知らせる物（流用しない） */
export type MakeNote = { readonly key: string } & (
  | { readonly kind: "needs"; readonly needs: readonly MakeNeed[]; readonly faults: readonly MakeFault[] }
  | { readonly kind: "refused"; readonly why: MakeRefusal }
  | { readonly kind: "lost"; readonly result: Extract<MakeReply, { kind: "lost" }>["result"] }
);

/** 新設: 頼んだ声のサンプルの様子（流用しない） */
export type VoiceSample = {
  readonly speaker: string;
  readonly speed: number;
  readonly state: "preparing" | "ready" | "failed";
  readonly why: FreeText | null;
};

export type MakeDialog =
  | { readonly kind: "order"; readonly item: Item; readonly number: number }
  | { readonly kind: "drop" | "stop"; readonly item: Item; readonly id: string }
  | { readonly kind: "attachStopped"; readonly item: Item; readonly id: string; readonly follow: VideoAsk };

/** 新設: 解説動画を作る画面の状態（流用しない: VideoBoard は付ける手順の状態） */
export type MakeBoard = {
  readonly data: Make | null;
  readonly sending: boolean;
  readonly note: MakeNote | null;
  readonly edits: Readonly<Record<string, OrderEdits>>;
  readonly dialog: MakeDialog | null;
  readonly sample: VoiceSample | null;
};

export const NO_MAKE: MakeBoard = { data: null, sending: false, note: null, edits: {}, dialog: null, sample: null };

export type MakeAction =
  | { readonly type: "makeHeard"; readonly make: Make }
  | { readonly type: "makeAsked"; readonly ask: MakeAsk }
  | { readonly type: "makeReplied"; readonly ask: MakeAsk; readonly reply: MakeReply }
  | { readonly type: "makeEdited"; readonly item: Item; readonly number: number; readonly edits: OrderEdits }
  | { readonly type: "makeDialog"; readonly dialog: MakeDialog | null };

/** 声の読みは、ほかの操作を止めない */
export const isVoiceAsk = (ask: MakeAsk): boolean => ask.act === "voices" || ask.act === "sample";

const noteKey = (ask: MakeAsk): string => videoKey(ask.item, "number" in ask ? ask.number : 0);

/** 作り直しが止まっているときは、作りかけを消す確かめを挟んで付ける。作っている間は付けない */
export function attachPlan(status: Make["status"]): "direct" | "confirmStop" | null {
  if (status === "ready") {
    return "direct";
  }
  return status === "remakeStopped" ? "confirmStop" : null;
}

const without = <T>(record: Readonly<Record<string, T>>, key: string): Readonly<Record<string, T>> =>
  Object.fromEntries(Object.entries(record).filter(([name]) => name !== key));

function asked(make: MakeBoard, ask: MakeAsk): MakeBoard {
  if (ask.act === "sample") {
    const { speaker, speed } = ask;
    return { ...make, sample: { speaker, speed, state: "preparing", why: null } };
  }
  return ask.act === "voices" ? make : { ...make, sending: true, note: null };
}

function voiced(make: MakeBoard, ask: MakeAsk, reply: Extract<MakeReply, { kind: "voice" }>): MakeBoard {
  const data = make.data === null ? null : { ...make.data, voices: reply.voices };
  if (ask.act !== "sample") {
    return { ...make, data };
  }
  const { speaker, speed } = ask;
  const why = reply.result === "failed" ? reply.why : null;
  return { ...make, data, sample: { speaker, speed, state: reply.result, why } };
}

/** 声の口が通らなければ、準備中のままにしない */
function voiceLost(make: MakeBoard): MakeBoard {
  return make.sample === null ? make : { ...make, sample: { ...make.sample, state: "failed" } };
}

function replied(make: MakeBoard, ask: MakeAsk, reply: MakeReply): MakeBoard {
  if (isVoiceAsk(ask) && reply.kind !== "voice") {
    return voiceLost(make);
  }
  const done = { ...make, sending: false };
  const key = noteKey(ask);
  switch (reply.kind) {
    case "voice":
      return voiced(make, ask, reply);
    case "started":
      return { ...done, note: null, dialog: null, edits: without(make.edits, key) };
    case "recorded":
      return { ...done, note: null, dialog: null };
    case "notReady":
      return { ...done, note: { key, kind: "needs", needs: reply.needs, faults: reply.faults } };
    case "refused":
      return { ...done, dialog: null, note: { key, kind: "refused", why: reply.why } };
    case "lost":
      return { ...done, dialog: null, note: { key, kind: "lost", result: reply.result } };
  }
}

export function makeReduced(make: MakeBoard, action: MakeAction): MakeBoard {
  switch (action.type) {
    case "makeHeard":
      return { ...make, data: action.make };
    case "makeAsked":
      return asked(make, action.ask);
    case "makeReplied":
      return replied(make, action.ask, action.reply);
    case "makeEdited": {
      const key = videoKey(action.item, action.number);
      return { ...make, edits: { ...make.edits, [key]: { ...make.edits[key], ...action.edits } } };
    }
    case "makeDialog":
      return { ...make, dialog: action.dialog };
  }
}

/** 別の要求へ移ると、確かめの窓と前の知らせを忘れる */
export const makeLeft = (make: MakeBoard): MakeBoard => ({ ...make, dialog: null, note: null, sample: null });

export const voicesOf = (make: MakeBoard): readonly MakeVoice[] => make.data?.voices.voices ?? [];
