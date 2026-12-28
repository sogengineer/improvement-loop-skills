import type { TalkReply } from "@/contract/loop-board.types";
import type { TalkAsk } from "@/domain/talk";

/** 新設: 返りと止める口の組。返事は分単位で待つので、途中でやめられる（流用しない） */
export type TalkCall = { readonly reply: Promise<TalkReply>; readonly stop: () => void };

/** 新設: 会話の口（流用しない: SteerSink は記録する操作で、止められない） */
export type TalkSink = { readonly talk: (ask: TalkAsk) => TalkCall };
