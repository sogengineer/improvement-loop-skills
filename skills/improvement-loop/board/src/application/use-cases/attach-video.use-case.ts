import type { BoardSource } from "@/application/ports/board-source.port";
import type { VideoSink } from "@/application/ports/change-sink.port";
import type { Clock } from "@/application/ports/clock.port";
import type { ScreenAction } from "@/application/screen-state";
import { type Reads, readPull } from "@/application/use-cases/poll-board.use-case";
import type { VideoReply } from "@/contract/loop-board.types";
import type { OpenDetail } from "@/domain/open-detail";
import type { VideoFetch } from "@/domain/poll-plan";
import type { Item } from "@/domain/route";
import { itemKey } from "@/domain/sending";
import { type VideoAsk, videoKey, type Watched, watched } from "@/domain/video";

/** 新設: 解説動画の手順が使う口と、読みの順番（流用しない: ChangeDeps は盤面も読み直す） */
export type VideoDeps = {
  readonly sink: VideoSink;
  readonly source: BoardSource;
  readonly clock: Clock;
  readonly reads: Reads;
  readonly opened: () => OpenDetail | null;
  readonly finished?: () => void;
};

/** 新設: 送っている鍵と、要求ごとに一番新しい様子読み（流用しない） */
export type VideoFlights = { readonly sending: Set<string>; readonly watching: Map<string, number> };

type Dispatch = (action: ScreenAction) => void;

const fetched = ({ source }: VideoDeps, item: Item): Promise<VideoFetch> =>
  source.fetchVideoJobs(item).catch((): VideoFetch => ({ kind: "failed" }));

/** 終わった後の本文で、動画の有無を出し直す。前に始めた読みは捨てる */
async function detailAgain({ source, reads, opened }: VideoDeps, dispatch: Dispatch): Promise<void> {
  reads.pull.expire();
  const detail = await readPull(source, opened(), reads.pull);
  if (detail !== null) {
    dispatch({ type: "detailed", detail });
  }
}

/** 新設: 1つの要求を読み続ける間の値（流用しない） */
type Watch = { readonly item: Item; readonly current: () => boolean };

async function poll(deps: VideoDeps, dispatch: Dispatch, watch: Watch, so: Watched): Promise<boolean> {
  if (!watch.current()) {
    return so.worked;
  }
  const result = await fetched(deps, watch.item);
  if (!watch.current()) {
    return so.worked;
  }
  dispatch({ type: "videoHeard", item: watch.item, fetched: result });
  const next = watched(so, result);
  if (next.done) {
    return next.worked;
  }
  await deps.clock.wait(1000);
  return poll(deps, dispatch, watch, next);
}

/** 開いている要求の作業が終わるまで1秒ごとに読む。changed は、書いた後かもしれないので本文を読み直す */
export async function watchVideo(
  deps: VideoDeps,
  flights: VideoFlights,
  dispatch: Dispatch,
  item: Item,
  changed: boolean,
): Promise<void> {
  const key = itemKey(item);
  const turn = (flights.watching.get(key) ?? 0) + 1;
  flights.watching.set(key, turn);
  const current = (): boolean => {
    const open = deps.opened();
    return flights.watching.get(key) === turn && open !== null && itemKey(open.item) === key;
  };
  const worked = await poll(deps, dispatch, { item, current }, { worked: changed, lost: 0, done: false });
  if (worked && current()) {
    deps.finished?.();
    await detailAgain(deps, dispatch);
  }
}

/** 返りが無くても書き始めていることがあるので、断られた時のほかは様子を読む */
function follow(deps: VideoDeps, flights: VideoFlights, dispatch: Dispatch, ask: VideoAsk, reply: VideoReply): void {
  const writes = ask.act === "attach" || ask.act === "remove";
  if (writes && reply.kind !== "refused") {
    watchVideo(deps, flights, dispatch, ask.item, true).catch(() => {
      flights.watching.delete(itemKey(ask.item));
    });
  }
}

/** 同じ PR へ同じ操作を送っている間は、口を呼ばない */
export function sendVideo(deps: VideoDeps, flights: VideoFlights, dispatch: Dispatch, ask: VideoAsk): void {
  const key = JSON.stringify([ask.act, videoKey(ask.item, ask.number)]);
  if (flights.sending.has(key)) {
    return;
  }
  flights.sending.add(key);
  dispatch({ type: "videoAsked", ask });
  deps.sink
    .video(ask)
    .catch((): VideoReply => ({ kind: "lost", result: "failed" }))
    .then((reply) => {
      flights.sending.delete(key);
      dispatch({ type: "videoReplied", ask, reply });
      follow(deps, flights, dispatch, ask, reply);
    })
    .catch(() => {
      flights.sending.delete(key);
    });
}
