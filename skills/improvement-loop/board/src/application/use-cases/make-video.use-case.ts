import type { BoardSource } from "@/application/ports/board-source.port";
import type { MakeSink } from "@/application/ports/change-sink.port";
import type { Clock } from "@/application/ports/clock.port";
import type { ScreenAction } from "@/application/screen-state";
import type { ReadOrder } from "@/application/use-cases/poll-board.use-case";
import type { MakeReply } from "@/contract/loop-board.types";
import { isVoiceAsk, type MakeAsk } from "@/domain/make";
import type { MakeFetch } from "@/domain/poll-plan";
import type { VideoAsk } from "@/domain/video";

/** 新設: 解説動画を作る手順が使う口と、様子の読みの順番（流用しない: VideoDeps は付ける手順） */
export type MakeDeps = {
  readonly sink: MakeSink;
  readonly source: BoardSource;
  readonly clock: Clock;
  readonly order: ReadOrder;
};

type Dispatch = (action: ScreenAction) => void;

export const VOICE_TRIES = 90;

/** 読めた様子だけを入れる。読めない回は前の様子を残す */
export async function readMake({ source, order }: MakeDeps, dispatch: Dispatch): Promise<void> {
  const turn = order.begin();
  const fetched = await source.fetchMake().catch((): MakeFetch => ({ kind: "failed" }));
  if (order.admits(turn, fetched) && fetched.kind === "ok") {
    dispatch({ type: "makeHeard", make: fetched.make });
  }
}

const preparing = (reply: MakeReply): boolean => reply.kind === "voice" && reply.result === "preparing";

async function deliver(deps: MakeDeps, dispatch: Dispatch, ask: MakeAsk, tries: number): Promise<MakeReply> {
  const reply = await deps.sink.make(ask).catch((): MakeReply => ({ kind: "lost", result: "failed" }));
  if (preparing(reply) && tries > 1) {
    await deps.clock.wait(2000);
    return deliver(deps, dispatch, ask, tries - 1);
  }
  dispatch({ type: "makeReplied", ask, reply });
  return reply;
}

/** 送る前に読んだ様子は、送った後には古いので捨てて読み直す。作りかけを消せたら、続けて付ける窓を開く */
async function run(
  deps: MakeDeps,
  dispatch: Dispatch,
  ask: MakeAsk,
  attach: (follow: VideoAsk) => void,
): Promise<void> {
  const reply = await deliver(deps, dispatch, ask, VOICE_TRIES);
  if (isVoiceAsk(ask)) {
    return;
  }
  deps.order.expire();
  await readMake(deps, dispatch);
  if (ask.act === "stop" && ask.follow !== undefined && reply.kind === "recorded") {
    attach(ask.follow);
  }
}

/** 同じ Mac の動画は1つなので、作る操作は1つずつ送る。声の読みは声ごとに分ける */
const flightOf = (ask: MakeAsk): string => (isVoiceAsk(ask) ? JSON.stringify(ask) : "make");

/** 声は飛んでいても選び直しを覚える。覚えないと、間に頼んだ別の声の返事が鳴る */
export function sendMake(
  deps: MakeDeps,
  flights: Set<string>,
  dispatch: Dispatch,
  ask: MakeAsk,
  attach: (follow: VideoAsk) => void,
): void {
  const key = flightOf(ask);
  const flying = flights.has(key);
  if (flying && !isVoiceAsk(ask)) {
    return;
  }
  dispatch({ type: "makeAsked", ask });
  if (flying) {
    return;
  }
  flights.add(key);
  run(deps, dispatch, ask, attach)
    .finally(() => {
      flights.delete(key);
    })
    .catch(() => {
      flights.delete(key);
    });
}
