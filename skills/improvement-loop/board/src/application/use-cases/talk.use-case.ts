import type { TalkCall, TalkSink } from "@/application/ports/talk-sink.port";
import type { ScreenAction } from "@/application/screen-state";
import type { TalkReply } from "@/contract/loop-board.types";
import { targetKey } from "@/domain/steering";
import type { TalkAsk } from "@/domain/talk";

/** 新設: 返りを待っている宛先と、その止め方（流用しない: やめた後の返りは宛先の鍵だけでは見分けられない） */
export type Flights = Map<string, { readonly stop: () => void }>;

const FAILED: TalkReply = { kind: "lost", result: "failed", why: null };

/** 同じ宛先を返りが来るまで二重に送らない。やめた後に届いた返りは捨てる。板は変わらないので読み直さない */
export function sayTalk(sink: TalkSink, flying: Flights, dispatch: (action: ScreenAction) => void, ask: TalkAsk): void {
  const key = targetKey(ask.item);
  if (flying.has(key)) {
    return;
  }
  let call: TalkCall | null = null;
  const mine = { stop: (): void => call?.stop() };
  flying.set(key, mine);
  dispatch({ type: "talkSent", ask });
  new Promise<TalkReply>((resolve) => {
    call = sink.talk(ask);
    resolve(call.reply);
  })
    .catch(() => FAILED)
    .then((reply) => {
      if (flying.get(key) === mine) {
        flying.delete(key);
        dispatch({ type: "talkReplied", item: ask.item, reply });
      }
    })
    .catch(() => {
      flying.delete(key);
    });
}

export function stopTalk(flying: Flights, dispatch: (action: ScreenAction) => void, key: string): void {
  flying.get(key)?.stop();
  flying.delete(key);
  dispatch({ type: "talkStopped", key });
}
