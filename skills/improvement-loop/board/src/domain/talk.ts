import type { FreeText, TalkLost, TalkReply } from "@/contract/loop-board.types";
import { type Item, ROUND_LANE } from "@/domain/route";
import {
  type Addition,
  additionKey,
  addReplied,
  conditionsOf,
  EMPTY_DRAFT,
  isSending,
  only,
  type SteerDraft,
  type SteeringState,
  steerCarried,
  steerDrafted,
  targetKey,
} from "@/domain/steering";

export const TALK_LIMIT = 18_000;
export const LINE_LIMIT = 40;
const FIELDS = ["title", "change", "criteria"] as const;

/** 新設: 会話の1つの文。送り返すので字のまま持つ（流用しない: 受け渡しの行は読むだけ） */
export type TalkLine = { readonly from: "human" | "ai"; readonly text: string };

/** 新設: 宛先1つの会話。before は1つ前の下書き、mended は返事が替えた欄（流用しない） */
export type Talk = {
  readonly lines: readonly TalkLine[];
  readonly input: string;
  readonly before: SteerDraft | null;
  readonly mended: readonly (keyof SteerDraft)[];
};

/** 新設: 返りを待っているか、通らなかったか（流用しない: Adding は「追加する」の様子） */
export type Talking =
  | { readonly kind: "waiting" }
  | { readonly kind: "lost"; readonly result: TalkLost; readonly why: FreeText | null };

/** 新設: 会話と様子の組。waits は手元に残さない（流用しない） */
export type TalkState = {
  readonly talks: Readonly<Record<string, Talk>>;
  readonly waits: Readonly<Record<string, Talking>>;
};

/** 新設: 下書きと会話は同時に替わるので、組で受けて組で返す（流用しない） */
export type Desk = { readonly steering: SteeringState; readonly talk: TalkState };

/** 新設: 会話の口へ送る物（流用しない: Addition は記録される操作） */
export type TalkAsk = { readonly item: Item; readonly talk: readonly TalkLine[]; readonly draft: SteerDraft };

export const EMPTY_TALK: Talk = { lines: [], input: "", before: null, mended: [] };
export const NOTHING_SAID: TalkState = { talks: {}, waits: {} };

export const isWaiting = ({ waits }: TalkState, key: string): boolean => waits[key]?.kind === "waiting";

const hasTalk = (talk: Talk | undefined): talk is Talk =>
  talk !== undefined && (talk.lines.length > 0 || talk.input.trim() !== "");

/** 会話か書きかけの文のある宛先の鍵 */
export const talkedKeys = ({ talks }: TalkState): readonly string[] =>
  Object.keys(talks).filter((key) => hasTalk(talks[key]));

/** 空の会話を残すと、手元の控えと一覧に残す宛先が増え続ける */
function put(talks: TalkState["talks"], key: string, talk: Talk): TalkState["talks"] {
  const empty = talk.lines.length === 0 && talk.input === "" && talk.before === null && talk.mended.length === 0;
  return empty ? only(talks, (name) => name !== key) : { ...talks, [key]: talk };
}

const calm = (waits: TalkState["waits"], ...keys: readonly string[]): TalkState["waits"] =>
  only(waits, (name) => !keys.includes(name));

const unadded = (steering: SteeringState, key: string): SteeringState => ({
  ...steering,
  adds: only(steering.adds, (name) => name !== key),
});

/** 返事を待つ間と「追加する」を送っている間は、書く物を何も受けない */
const isFrozen = ({ steering, talk }: Desk, key: string): boolean => isWaiting(talk, key) || isSending(steering, key);

/** 配る側の本文の上限に収まるように、画面が持つ字の合計を抑える。超えた分を返す */
export function overOf(talk: Talk, draft: SteerDraft): number {
  const texts = [...talk.lines.map((line) => line.text), talk.input, draft.title, draft.change, draft.criteria];
  return Math.max(0, texts.reduce((sum, text) => sum + text.length, 0) - TALK_LIMIT);
}

/** 送れるときだけ送る物を返す。進行中の要求には題の欄が無いので、題は送らない */
export function askOf(desk: Desk, item: Item): TalkAsk | null {
  const key = targetKey(item);
  const talk = desk.talk.talks[key] ?? EMPTY_TALK;
  const written = desk.steering.drafts[key] ?? EMPTY_DRAFT;
  const draft = item.lane === ROUND_LANE ? written : { ...written, title: "" };
  const text = talk.input.trim();
  const held = isFrozen(desk, key) || text === "" || talk.lines.length >= LINE_LIMIT || overOf(talk, draft) > 0;
  return held ? null : { item, talk: [...talk.lines, { from: "human", text }], draft };
}

/** 待つ間の入力欄は送った直後の空の字を呼ぶので、受けると送った字が消える */
export function talkTyped(desk: Desk, key: string, input: string): Desk {
  if (isFrozen(desk, key)) {
    return desk;
  }
  const talks = put(desk.talk.talks, key, { ...(desk.talk.talks[key] ?? EMPTY_TALK), input });
  return { steering: unadded(desk.steering, key), talk: { talks, waits: calm(desk.talk.waits, key) } };
}

/** 送った字は input に残したまま待つ。失敗・やめる・読み込み直しで入力欄に戻すため */
export function talkSent(desk: Desk, ask: TalkAsk): Desk {
  if (askOf(desk, ask.item) === null) {
    return desk;
  }
  const waits = { ...desk.talk.waits, [targetKey(ask.item)]: { kind: "waiting" } as const };
  return { ...desk, talk: { ...desk.talk, waits } };
}

/** 新設: 返事が来た返り（流用しない: 通らなかった返りと分けて受ける） */
type Said = Extract<TalkReply, { kind: "said" }>;

/** 題も条件も1行で送る。題に改行などの制御文字が残ると、ボタンは押せるのに配る側が断る */
const oneLine = (text: string): string => text.replace(/\p{Cc}\s*/gu, " ").trim();

function replyDraft(item: Item, current: SteerDraft, { draft }: Said): SteerDraft {
  const criteria = draft.criteria.map((one) => oneLine(one)).filter((one) => one !== "");
  const title = item.lane === ROUND_LANE ? oneLine(draft.title) : current.title;
  return { title, change: draft.change, criteria: criteria.join("\n") };
}

/** 比べる字。条件は箇条の字を取って送るので、取った形で比べないと、人の箇条が「直しました」になる */
const plain = (field: keyof SteerDraft, text: string): string =>
  field === "criteria" ? conditionsOf(text).join("\n") : text.trim();

/** 何も替えない返事（質問への答え）で、1つ前の下書きへ戻る先を消さない */
function said(desk: Desk, item: Item, talk: Talk, reply: Said): Desk {
  const key = targetKey(item);
  const current = desk.steering.drafts[key] ?? EMPTY_DRAFT;
  const got = replyDraft(item, current, reply);
  const mended = FIELDS.filter((field) => plain(field, current[field]) !== plain(field, got[field]));
  const next: SteerDraft = { ...current, ...Object.fromEntries(mended.map((field) => [field, got[field]])) };
  const lines: readonly TalkLine[] = [
    ...talk.lines,
    { from: "human", text: talk.input.trim() },
    { from: "ai", text: reply.say },
  ];
  const changed = mended.length > 0;
  const before = changed ? current : talk.before;
  const drafts = changed ? { ...desk.steering.drafts, [key]: next } : desk.steering.drafts;
  const talks = put(desk.talk.talks, key, { lines, input: "", before, mended });
  return { steering: unadded({ ...desk.steering, drafts }, key), talk: { talks, waits: calm(desk.talk.waits, key) } };
}

export function talkReplied(desk: Desk, item: Item, reply: TalkReply): Desk {
  const key = targetKey(item);
  const talk = desk.talk.talks[key];
  if (talk === undefined || !isWaiting(desk.talk, key)) {
    return desk;
  }
  if (reply.kind === "said") {
    return said(desk, item, talk, reply);
  }
  const lost: Talking = { kind: "lost", result: reply.result, why: reply.why };
  return { ...desk, talk: { ...desk.talk, waits: { ...desk.talk.waits, [key]: lost } } };
}

export function talkStopped(desk: Desk, key: string): Desk {
  return isWaiting(desk.talk, key) ? { ...desk, talk: { ...desk.talk, waits: calm(desk.talk.waits, key) } } : desk;
}

/** 今の下書きと1つ前を入れ替えるので、続けて2回で元に戻る */
export function draftSwapped(desk: Desk, key: string): Desk {
  const talk = desk.talk.talks[key];
  if (!talk?.before || isFrozen(desk, key)) {
    return desk;
  }
  const drafts = { ...desk.steering.drafts, [key]: talk.before };
  const before = desk.steering.drafts[key] ?? EMPTY_DRAFT;
  return {
    steering: unadded({ ...desk.steering, drafts }, key),
    talk: { ...desk.talk, talks: put(desk.talk.talks, key, { ...talk, before, mended: [] }) },
  };
}

export function talkRenewed(desk: Desk, key: string): Desk {
  const talk = desk.talk.talks[key];
  if (talk === undefined || isFrozen(desk, key)) {
    return desk;
  }
  const talks = put(desk.talk.talks, key, { ...EMPTY_TALK, input: talk.input });
  return { ...desk, talk: { talks, waits: calm(desk.talk.waits, key) } };
}

/** 人が直した欄には「直しました」を残さない。送っている間は steerDrafted が受けない */
export function deskDrafted(desk: Desk, key: string, draft: SteerDraft): Desk {
  const steering = isWaiting(desk.talk, key) ? desk.steering : steerDrafted(desk.steering, key, draft);
  if (steering === desk.steering) {
    return desk;
  }
  const talk = desk.talk.talks[key];
  if (talk === undefined) {
    return { ...desk, steering };
  }
  const old = desk.steering.drafts[key] ?? EMPTY_DRAFT;
  const mended = talk.mended.filter((field) => draft[field] === old[field]);
  return { steering, talk: { ...desk.talk, talks: put(desk.talk.talks, key, { ...talk, mended }) } };
}

/** 移した先は別の下書きなので、1つ前の下書きと直した欄は持って行かない */
function talkCarried(talk: TalkState, source: string, target: string, { lines, input }: Talk): TalkState {
  const left = only(talk.talks, (name) => name !== source);
  return { talks: put(left, target, { ...EMPTY_TALK, lines, input }), waits: calm(talk.waits, source, target) };
}

/** 下書きと会話は一緒に移るか、どちらも動かないかにする */
export function deskCarried(desk: Desk, from: Item | null, to: Item): Desk {
  const [source, target] = [targetKey(from), targetKey(to)];
  if (isWaiting(desk.talk, source) || isWaiting(desk.talk, target) || hasTalk(desk.talk.talks[target])) {
    return desk;
  }
  const moved = desk.talk.talks[source];
  const along = hasTalk(moved);
  const steering = steerCarried(desk.steering, from, to, along);
  if (steering === desk.steering) {
    return desk;
  }
  return { steering, talk: along ? talkCarried(desk.talk, source, target, moved) : desk.talk };
}

/** 「追加する」が届いたら、下書きと一緒に会話も消す */
export function deskAdded(desk: Desk, addition: Addition, result: Parameters<typeof addReplied>[2]): Desk {
  const steering = addReplied(desk.steering, addition, result);
  if (result !== "recorded" || addition.kind === "cancel") {
    return { ...desk, steering };
  }
  const key = additionKey(addition);
  const talks = only(desk.talk.talks, (name) => name !== key);
  return { steering, talk: { talks, waits: calm(desk.talk.waits, key) } };
}
