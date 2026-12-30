import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ChangeSink } from "@/application/ports/change-sink.port";
import type { Prefs } from "@/application/ports/prefs.port";
import type { SteerSink } from "@/application/ports/steer-sink.port";
import { boardSession } from "@/application/use-cases/board-session.use-case";
import type { Board, LoopBoard, SendResult } from "@/contract/loop-board.types";
import type { ConflictsFetch, DetailFetch, PullFetch, PullsFetch } from "@/domain/poll-plan";
import { formatRoute, type Item, type Route, type Scope, viewOf } from "@/domain/route";
import { BoardRoot } from "@/interface/app/BoardRoot";
import { boardWith, NOW } from "./boards";
import {
  fakeAnswerSink,
  fakeChangeSink,
  fakeClock,
  fakeLanguage,
  fakeLocation,
  fakeNotifier,
  fakePrefs,
  fakeSource,
  fakeSteerSink,
  fakeTalkSink,
  returnedDetail,
} from "./fakes";

type Live = ReturnType<typeof render> & {
  readonly urlHash: ReturnType<typeof fakeLocation>;
  readonly answers: ReturnType<typeof fakeAnswerSink>;
  readonly talks: ReturnType<typeof fakeTalkSink>;
  readonly user: ReturnType<typeof userEvent.setup>;
  readonly poll: (board: Board) => void;
};

/** 新設: 完了の画面で開くときに、GitHub の口が返す物（流用しない） */
type DoneFeed = {
  readonly pulls?: PullsFetch;
  readonly themePulls?: PullFetch;
  readonly fetchThemePulls?: () => PullFetch | Promise<PullFetch>;
  readonly fetchPulls?: () => PullsFetch;
  readonly changes?: ChangeSink;
  readonly conflicts?: () => Promise<ConflictsFetch>;
};

/** 新設: 追加の指定の試験で始める画面と、送る口（流用しない） */
type SteerFeed = { readonly steers: SteerSink; readonly view?: Route["view"] };

/** 本物の手順と reducer で画面を動かす。間合いは poll を呼ぶまで来ず、呼んだ後はその板を返し続ける */
export function liveBoard(
  boards: readonly Board[],
  item: Item | null = null,
  reply: SendResult | Promise<SendResult> = "recorded",
  answering = true,
  prefs: Prefs = fakePrefs(),
  scope: Scope = { kind: "all" },
  detail: (item: Item) => DetailFetch = returnedDetail,
  done: DoneFeed | null = null,
  steer: SteerFeed | null = null,
): Live {
  const view = done === null ? steer?.view : "done";
  const urlHash = fakeLocation(formatRoute({ scope, item, ...viewOf(view) }));
  const answers = fakeAnswerSink(reply, answering);
  const opening = fakeSource(
    boards.map((board) => ({ kind: "ok", board })),
    detail,
    done?.pulls,
    done?.themePulls,
  );
  const talks = fakeTalkSink();
  const waiting: (() => void)[] = [];
  let polled: Board | null = null;
  const session = boardSession({
    source: {
      fetchTheme: opening.fetchTheme,
      fetchPulls: () => (done?.fetchPulls ? Promise.resolve(done.fetchPulls()) : opening.fetchPulls()),
      fetchThemePulls: (item) =>
        done?.fetchThemePulls ? Promise.resolve(done.fetchThemePulls()) : opening.fetchThemePulls(item),
      fetchConflicts: done?.conflicts ?? opening.fetchConflicts,
      fetchBoard: () => (polled === null ? opening.fetchBoard() : Promise.resolve({ kind: "ok", board: polled })),
    },
    clock: { ...fakeClock(NOW), wait: () => new Promise<void>((resolve) => waiting.push(resolve)) },
    prefs,
    notifier: fakeNotifier("unsupported"),
    urlHash,
    answers,
    changes: done?.changes ?? fakeChangeSink(),
    steers: steer?.steers ?? fakeSteerSink(),
    talks,
    language: fakeLanguage(),
  });
  const root = render(<BoardRoot session={session} />);
  const poll = (board: Board): void => {
    polled = board;
    for (const go of waiting.splice(0)) {
      go();
    }
  };
  return { ...root, urlHash, answers, talks, user: userEvent.setup(), poll };
}

/** 完了の画面から始める。GitHub の口は、渡さなければ聞けない */
export const liveDone = (board: Board, item: Item | null = null, feed: DoneFeed = {}): Live =>
  liveBoard([board], item, "recorded", true, fakePrefs(), { kind: "all" }, returnedDetail, feed);

/** 新設: 追加の指定の画面で開くときに差し替える物。view を渡さなければ追加の指定から始める（流用しない） */
type SteerGiven = {
  readonly item?: Item | null;
  readonly view?: "progress" | "done";
  readonly scope?: Scope;
  readonly answering?: boolean;
  readonly prefs?: Prefs;
  readonly detail?: (item: Item) => DetailFetch;
};

const STARTS = { progress: undefined, done: "done", steer: "steer" } as const;

/** 追加の指定の画面から始める。送った物は steers の側で照らす */
export const liveSteer = (board: Board, steers: SteerSink, given: SteerGiven = {}): Live =>
  liveBoard(
    [board],
    given.item ?? null,
    "recorded",
    given.answering ?? true,
    given.prefs ?? fakePrefs(),
    given.scope ?? { kind: "all" },
    given.detail ?? returnedDetail,
    null,
    { steers, ...viewOf(STARTS[given.view ?? "steer"]) },
  );

type LiveLoop = Omit<Live, "poll"> & { readonly poll: (loop: LoopBoard) => void };

/** ループ1つを選んだ画面。引き出しの試験は、1つのループの移り変わりだけを書けばよい */
export function liveLoop(
  loops: readonly LoopBoard[],
  lane: string | null = null,
  reply: SendResult | Promise<SendResult> = "recorded",
  answering = true,
  prefs: Prefs = fakePrefs(),
  detail: (item: Item) => DetailFetch = returnedDetail,
): LiveLoop {
  const key = loops[0]?.key ?? "";
  const item = lane === null ? null : { loop: key, lane };
  const boards = loops.map((loop) => boardWith(loop));
  const run = liveBoard(boards, item, reply, answering, prefs, { kind: "loop", key }, detail);
  return {
    ...run,
    poll: (loop) => {
      run.poll(boardWith(loop));
    },
  };
}

/** そのループを選んだまま、引き出しを開く URL。at は選ぶ駅の番号 */
export const openUrl = (loop: LoopBoard, lane: string, at?: number): string =>
  formatRoute({
    scope: { kind: "loop", key: loop.key },
    item: { loop: loop.key, lane },
    ...(at === undefined ? {} : { at }),
  });

/** 道の図（横の形）。中身を読むまでは無い */
export const figureIn = (root: ParentNode): Element | null => root.querySelector(".lb-drawer .lb-route-flat figure");

/** 図の駅のリンクの名前。押せない「これから」の駅は入らない */
export const stopNamesIn = (root: ParentNode): readonly string[] =>
  [...(figureIn(root)?.querySelectorAll("a") ?? [])].map((a) => a.getAttribute("aria-label") ?? "");

/** 開き切った引き出し。部品は中身を出した後で窓を開き、それまで中のボタンは role で見つからない */
export const drawerIn = (root: ParentNode): HTMLElement | null => root.querySelector("dialog[open] .lb-drawer");

export const button = (name: string | RegExp): HTMLElement => screen.getByRole("button", { name });

/** 引き出しの問いの案のラジオ。言語の2択もラジオなので、引き出しの中だけを数える */
export const choiceRadios = (): HTMLInputElement[] =>
  screen.queryAllByRole<HTMLInputElement>("radio").filter((radio) => radio.closest(".lb-drawer") !== null);
