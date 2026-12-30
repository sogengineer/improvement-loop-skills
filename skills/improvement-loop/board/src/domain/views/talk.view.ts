import type { FreeText, TalkLost } from "@/contract/loop-board.types";
import { type Item, ROUND_LANE } from "@/domain/route";
import { EMPTY_DRAFT } from "@/domain/steering";
import { askOf, type Desk, EMPTY_TALK, isWaiting, LINE_LIMIT, overOf, type TalkAsk } from "@/domain/talk";

/** 新設: 会話の見せる形。部品はこの値だけで描く（流用しない） */
export type TalkView = {
  readonly opening: "none" | "round" | "theme";
  readonly lines: readonly { readonly id: string; readonly from: "human" | "ai"; readonly text: FreeText }[];
  readonly waiting: boolean;
  readonly input: string;
  readonly closed: boolean;
  readonly ask: TalkAsk | null;
  readonly over: number;
  readonly full: boolean;
  readonly lost: { readonly result: TalkLost; readonly why: FreeText | null } | null;
  readonly renews: boolean;
  readonly mended: boolean;
};

/** 新設: 会話を組む値。domain は自由文を作れないので、包む関数を画面から受ける（流用しない） */
export type TalkSeat = {
  readonly desk: Desk;
  readonly key: string;
  readonly item: Item | null;
  readonly sending: boolean;
  readonly freeText: (text: string) => FreeText;
};

/** 部品は Enter で、送れたかを見ずに自分の字を消す。送れない間は Enter を渡さない */
export const holdsEnter = (
  { ask }: Pick<TalkView, "ask">,
  { key, shiftKey, composing }: { readonly key: string; readonly shiftKey: boolean; readonly composing: boolean },
): boolean => key === "Enter" && !shiftKey && !composing && ask === null;

const openingOf = (item: Item | null): TalkView["opening"] => {
  if (item === null) {
    return "none";
  }
  return item.lane === ROUND_LANE ? "round" : "theme";
};

/** 待つ間だけ、送った字を文の後ろに並べて入力欄を空に見せる */
export function talkView({ desk, key, item, sending, freeText }: TalkSeat): TalkView {
  const talk = desk.talk.talks[key] ?? EMPTY_TALK;
  const wait = desk.talk.waits[key];
  const waiting = isWaiting(desk.talk, key);
  const pending = waiting ? [{ from: "human" as const, text: talk.input.trim() }] : [];
  return {
    opening: openingOf(item),
    lines: [...talk.lines, ...pending].map(({ from, text }, i) => ({
      id: `line-${String(i + 1)}`,
      from,
      text: freeText(text),
    })),
    waiting,
    input: waiting ? "" : talk.input,
    closed: item === null || sending,
    ask: item === null ? null : askOf(desk, item),
    over: overOf(talk, desk.steering.drafts[key] ?? EMPTY_DRAFT),
    full: talk.lines.length >= LINE_LIMIT,
    lost: wait?.kind === "lost" ? { result: wait.result, why: wait.why } : null,
    renews: talk.lines.length > 0,
    mended: talk.mended.length > 0,
  };
}
