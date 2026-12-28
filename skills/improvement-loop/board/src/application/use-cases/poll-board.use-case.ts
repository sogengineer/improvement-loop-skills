import type { BoardSource } from "@/application/ports/board-source.port";
import type { Clock } from "@/application/ports/clock.port";
import type { ScreenAction } from "@/application/screen-state";
import type { OpenDetail } from "@/domain/open-detail";
import { nextPollDelay } from "@/domain/poll-delay";
import { failuresAfter, type ItemDetail, type LoadKind, type PollOutcome, type PullsFetch } from "@/domain/poll-plan";

/** 新設: 読みの順番を配り、返った結果を使ってよいかを答える口（流用しない） */
export type ReadOrder = {
  readonly begin: () => number;
  readonly admits: (order: number, fetched: { readonly kind: LoadKind }) => boolean;
  readonly expire: () => void;
};

/** 新設: 順番の口の組。盤面・theme・pull.json・pulls.json は別々に返るので、別々に比べる（流用しない） */
export type Reads = {
  readonly board: ReadOrder;
  readonly theme: ReadOrder;
  readonly pull: ReadOrder;
  readonly pulls: ReadOrder;
};

/** 返る順は始めた順と違いうる。画面と通知が別々に比べると、片方だけが古い結果を受けるので、ここで決める */
export function readOrder(): ReadOrder {
  let begun = 0;
  let used = 0;
  return {
    begin: () => {
      begun += 1;
      return begun;
    },
    admits: (order, fetched) => {
      if (order < used) {
        return false;
      }
      used = fetched.kind === "failed" ? used : order;
      return true;
    },
    expire: () => {
      used = begun + 1;
    },
  };
}

/** 新設: 取りに行きを回す手順に渡すもの（流用しない） */
export type PollDeps = {
  readonly source: BoardSource;
  readonly clock: Clock;
  readonly reads: Reads;
  readonly opened: () => OpenDetail | null;
  readonly report: (outcome: PollOutcome, at: number) => void;
  readonly stopped: () => boolean;
};

/** 順は一緒に待つ物がそろってから確かめる。待つ間に後の読みが入ると、古い中身で上書きするため */
async function themeWith<T>(
  other: Promise<T>,
  source: BoardSource,
  open: OpenDetail | null,
  reads: ReadOrder,
): Promise<readonly [T, ItemDetail | null]> {
  if (open === null) {
    return [await other, null];
  }
  const { item } = open;
  const order = reads.begin();
  const [value, theme] = await Promise.all([other, source.fetchTheme(item)]);
  return [value, reads.admits(order, theme) ? { item, theme, pulls: null } : null];
}

/** 開いている要求の theme。開いていなければ口を呼ばず、前に始めた読みが遅れて返ったときも null */
export async function readTheme(
  source: BoardSource,
  open: OpenDetail | null,
  reads: ReadOrder,
): Promise<ItemDetail | null> {
  const [, detail] = await themeWith(Promise.resolve(null), source, open, reads);
  return detail;
}

/** 開いている要求の PR。聞くのは完了の画面だけ */
export async function readPull(
  source: BoardSource,
  open: OpenDetail | null,
  reads: ReadOrder,
): Promise<ItemDetail | null> {
  if (open === null || open.pulls === null) {
    return null;
  }
  const { item } = open;
  const order = reads.begin();
  const pulls = await source.fetchThemePulls(item);
  return reads.admits(order, pulls) ? { item, theme: null, pulls } : null;
}

/** PR の一覧。前に始めた読みが遅れて返ったら null */
export async function readPulls(source: BoardSource, reads: ReadOrder): Promise<PullsFetch | null> {
  const order = reads.begin();
  const pulls = await source.fetchPulls();
  return reads.admits(order, pulls) ? pulls : null;
}

/** 1回の読み。板と theme を一緒に返し、カードの状態と道が食い違わないようにする。PR は待たない */
export async function readOnce(source: BoardSource, open: OpenDetail | null, reads: ReadOrder): Promise<PollOutcome> {
  const [fetched, detail] = await themeWith(source.fetchBoard(), source, open, reads);
  return { fetched, detail };
}

const fulfilledOf = <T>(settled: PromiseSettledResult<T>): T | null =>
  settled.status === "fulfilled" ? settled.value : null;

/** 新設: 送った後の読み直しに要る口と、読みの順番（流用しない: PollDeps は回り続ける手順） */
export type ReadDeps = {
  readonly source: BoardSource;
  readonly clock: Clock;
  readonly reads: Reads;
  readonly opened: () => OpenDetail | null;
};

/** 板と theme は一緒に入れ、カードと道が食い違わないようにする */
export async function boardAgain(
  { source, clock, reads, opened }: ReadDeps,
  dispatch: (action: ScreenAction) => void,
): Promise<void> {
  const order = reads.board.begin();
  const [board, theme] = await Promise.allSettled([source.fetchBoard(), readTheme(source, opened(), reads.theme)]);
  const fetched = fulfilledOf(board) ?? { kind: "failed" };
  if (reads.board.admits(order, fetched)) {
    dispatch({ type: "polled", outcome: { fetched, detail: fulfilledOf(theme) }, at: clock.now() });
  }
}

/** 取る → 状態に入れる → 間合いを待つ、を止めるまで繰り返す。同時に取りに行くのは1本だけ */
export async function runPolling(deps: PollDeps): Promise<void> {
  let failures = 0;
  while (!deps.stopped()) {
    const order = deps.reads.board.begin();
    const outcome = await readOnce(deps.source, deps.opened(), deps.reads.theme);
    if (deps.reads.board.admits(order, outcome.fetched)) {
      deps.report(outcome, deps.clock.now());
    }
    failures = failuresAfter(failures, outcome);
    await deps.clock.wait(nextPollDelay(failures));
  }
}
