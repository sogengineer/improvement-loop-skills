import type { AnswerSink } from "@/application/ports/answer-sink.port";
import type { BoardSource } from "@/application/ports/board-source.port";
import type { ChangeSink, MakeSink, VideoSink } from "@/application/ports/change-sink.port";
import type { Clock } from "@/application/ports/clock.port";
import type { LanguageChoice } from "@/application/ports/language.port";
import type { Location } from "@/application/ports/location.port";
import type { AlertText, Notifier } from "@/application/ports/notifier.port";
import type { Prefs } from "@/application/ports/prefs.port";
import type { SteerSink } from "@/application/ports/steer-sink.port";
import type { TalkSink } from "@/application/ports/talk-sink.port";
import { initialState, type ScreenAction, type ScreenState } from "@/application/screen-state";
import { addSteering } from "@/application/use-cases/add-steering.use-case";
import { sendVideo, type VideoFlights, watchVideo } from "@/application/use-cases/attach-video.use-case";
import { changePulls } from "@/application/use-cases/change-pulls.use-case";
import { type MakeDeps, readMake, sendMake } from "@/application/use-cases/make-video.use-case";
import {
  boardAgain,
  type ReadOrder,
  type Reads,
  readOnce,
  readOrder,
  readPull,
  readTheme,
  runPolling,
} from "@/application/use-cases/poll-board.use-case";
import { runPulls } from "@/application/use-cases/poll-pulls.use-case";
import { type Flights, sayTalk, stopTalk } from "@/application/use-cases/talk.use-case";
import { turnWatcher } from "@/application/use-cases/turn-alerts.use-case";
import type { SendResult } from "@/contract/loop-board.types";
import type { Change } from "@/domain/changes";
import type { Language } from "@/domain/language";
import type { MakeAsk } from "@/domain/make";
import { isMerging } from "@/domain/merging";
import { type OpenDetail, openDetail } from "@/domain/open-detail";
import type { ItemDetail } from "@/domain/poll-plan";
import { escapeTarget, formatRoute, type Item, keptView, parseRoute, type Route } from "@/domain/route";
import { flightKey, itemKey, type SendingState, type SendRequest } from "@/domain/sending";
import type { Addition, SteeringState } from "@/domain/steering";
import { NOTHING_SAID, type TalkAsk, type TalkState } from "@/domain/talk";
import type { VideoAsk } from "@/domain/video";

/** 新設: 外の世界との口の組。composition が実体を結んで渡す（流用しない） */
export type BoardPorts = {
  readonly source: BoardSource;
  readonly clock: Clock;
  readonly prefs: Prefs;
  readonly notifier: Notifier;
  readonly urlHash: Location;
  readonly answers: AnswerSink;
  readonly changes: ChangeSink & VideoSink & MakeSink;
  readonly steers: SteerSink;
  readonly talks: TalkSink;
  readonly language: LanguageChoice;
};

/** 新設: 画面の根が使う手順の組。画面は口を直に読まず、この手順だけを呼ぶ（流用しない） */
export type BoardSession = {
  readonly opening: () => ScreenState;
  readonly start: (
    dispatch: (action: ScreenAction) => void,
    current: () => ScreenState,
    tick: (now: number) => void,
    alertText: (language: Language) => AlertText,
  ) => () => void;
  readonly chooseLanguage: (dispatch: (action: ScreenAction) => void, language: Language) => void;
  readonly askAlerts: (dispatch: (action: ScreenAction) => void) => void;
  readonly go: (route: Route) => void;
  readonly read: (dispatch: (action: ScreenAction) => void, open: OpenDetail | null) => void;
  readonly send: (dispatch: (action: ScreenAction) => void, loop: string, request: SendRequest, item?: Item) => void;
  readonly change: (dispatch: (action: ScreenAction) => void, change: Change) => void;
  readonly add: (dispatch: (action: ScreenAction) => void, addition: Addition) => void;
  readonly talk: (dispatch: (action: ScreenAction) => void, ask: TalkAsk) => void;
  readonly stopTalk: (dispatch: (action: ScreenAction) => void, key: string) => void;
  readonly readConflicts: (dispatch: (action: ScreenAction) => void, item: Item) => void;
  readonly video: (dispatch: (action: ScreenAction) => void, ask: VideoAsk) => void;
  readonly watchVideo: (dispatch: (action: ScreenAction) => void, item: Item) => void;
  readonly make: (dispatch: (action: ScreenAction) => void, ask: MakeAsk) => void;
  readonly reload: () => void;
  readonly keepDrafts: (drafts: SendingState["drafts"]) => void;
  readonly keepClosed: (ids: readonly string[]) => void;
  readonly keepSteers: (drafts: SteeringState["drafts"]) => void;
  readonly keepTalks: (talks: TalkState["talks"]) => void;
  readonly now: () => number;
  readonly offsetMinutes: () => number;
};

/** 1秒ごとに時刻を知らせる。更新が止まったかを「今」と比べるため */
async function ticking(clock: Clock, tick: (now: number) => void, stopped: () => boolean): Promise<void> {
  while (!stopped()) {
    await clock.wait(1000);
    tick(clock.now());
  }
}

/** 新設: 始めた後と前で替わる値（中身の読みと、手順の止め方）と、読みの順番（流用しない） */
type Running = {
  opened: () => OpenDetail | null;
  halt: () => void;
  readonly reads: Reads;
  readonly makes: ReadOrder;
};

/** 始める前は URL だけから開く。完了の一覧の一番上は、状態を持つ画面が始めてから分かる */
function idle(ports: BoardPorts): Running {
  return {
    opened: () => {
      const route = parseRoute(ports.urlHash.read());
      return openDetail(route.item, route.view === "done");
    },
    halt: () => undefined,
    reads: { board: readOrder(), theme: readOrder(), pull: readOrder(), pulls: readOrder() },
    makes: readOrder(),
  };
}

const makeDeps = (ports: BoardPorts, running: Running): MakeDeps => {
  const { changes: sink, source, clock } = ports;
  return { sink, source, clock, order: running.makes };
};

/** 解説動画の様子は、PR の欄を出している間だけ PR の様子の間合いで読む */
function showMake(
  ports: BoardPorts,
  running: Running,
  dispatch: (action: ScreenAction) => void,
  open: OpenDetail | null,
): void {
  if (open !== null && open.pulls !== null) {
    readMake(makeDeps(ports, running), dispatch).catch(() => {
      running.halt();
    });
  }
}

/** 開く要求か画面が替わったときに、次の回を待たずに中身を取る */
function read(
  ports: BoardPorts,
  running: Running,
  dispatch: (action: ScreenAction) => void,
  open: OpenDetail | null,
): void {
  const show = (detail: ItemDetail | null): void => {
    if (detail !== null) {
      dispatch({ type: "detailed", detail });
    }
  };
  const halt = (): void => {
    running.halt();
  };
  readTheme(ports.source, open, running.reads.theme).then(show).catch(halt);
  if (ports.urlHash.visible()) {
    showMake(ports, running, dispatch, open);
    readPull(ports.source, open, running.reads.pull).then(show).catch(halt);
  }
}

/** ぶつかった所は窓を開いたときに1回だけ読み、口が投げても読めなかったと知らせる */
function readConflicts(ports: BoardPorts, dispatch: (action: ScreenAction) => void, item: Item): void {
  ports.source
    .fetchConflicts(item)
    .then((fetched) => {
      dispatch({ type: "conflictsRead", item, fetched });
    })
    .catch(() => {
      dispatch({ type: "conflictsRead", item, fetched: { kind: "failed" } });
    });
}

/** 取りに行き・URL の変化・Esc・時刻を結び、止める関数を返す */
function start(
  ports: BoardPorts,
  running: Running,
  dispatch: (action: ScreenAction) => void,
  current: () => ScreenState,
  tick: (now: number) => void,
  alertText: (language: Language) => AlertText,
): () => void {
  let stopped = false;
  const isStopped = (): boolean => stopped;
  const halt = (): void => {
    stopped = true;
  };
  running.opened = () => current().detail;
  running.halt = halt;
  const offChange = ports.urlHash.onChange((hash) => {
    dispatch({ type: "routeChanged", route: parseRoute(hash) });
  });
  const offEscape = ports.urlHash.onEscape(() => {
    const target = escapeTarget(current().route);
    if (target !== null) {
      ports.urlHash.push(formatRoute(target));
    }
  });
  const watch = turnWatcher(ports, () => alertText(current().language));
  runPolling({
    source: ports.source,
    clock: ports.clock,
    reads: running.reads,
    opened: running.opened,
    report: (outcome, at) => {
      dispatch({ type: "polled", outcome, at });
      watch(outcome);
    },
    stopped: isStopped,
  }).catch(halt);
  runPulls({
    source: ports.source,
    clock: ports.clock,
    view: () => keptView(parseRoute(ports.urlHash.read()).view),
    visible: ports.urlHash.visible,
    opened: running.opened,
    reads: running.reads,
    merging: () => isMerging(current().pulls),
    report: (fetched) => {
      dispatch({ type: "pulled", fetched });
      showMake(ports, running, dispatch, running.opened());
    },
    detailed: (detail) => {
      dispatch({ type: "detailed", detail });
    },
    stopped: isStopped,
  }).catch(halt);
  ticking(ports.clock, tick, isStopped).catch(halt);
  return () => {
    stopped = true;
    offChange();
    offEscape();
  };
}

/** 利用者が押したときだけ許可の問いを出し、結果の状態を知らせる。投げたときも今の状態を知らせる */
function askAlerts(ports: BoardPorts, dispatch: (action: ScreenAction) => void): void {
  ports.notifier
    .request()
    .then((permission) => {
      dispatch({ type: "alertsChanged", permission });
    })
    .catch(() => {
      dispatch({ type: "alertsChanged", permission: ports.notifier.permission() });
    });
}

/** 前の言語の読みが後から届いても上書きしないように無効にしてから、サーバーの字を読み直す */
function chooseLanguage(
  ports: BoardPorts,
  running: Running,
  dispatch: (action: ScreenAction) => void,
  language: Language,
): void {
  ports.language.choose(language);
  dispatch({ type: "languageChosen", language });
  running.reads.board.expire();
  running.reads.theme.expire();
  const { source, clock } = ports;
  boardAgain({ source, clock, reads: running.reads, opened: () => running.opened() }, dispatch).catch(() => {
    running.halt();
  });
}

/** 記録できたときと番が終わっていたときは読み直し、前の画面に戻って見えないようにしてから返りを知らせる */
async function refreshed(
  ports: BoardPorts,
  running: Running,
  dispatch: (action: ScreenAction) => void,
  result: SendResult,
): Promise<void> {
  if (result === "recorded" || result === "gone") {
    const { board, theme } = running.reads;
    const order = board.begin();
    const outcome = await readOnce(ports.source, running.opened(), theme);
    if (board.admits(order, outcome.fetched)) {
      dispatch({ type: "polled", outcome, at: ports.clock.now() });
    }
  }
}

/** 送って返りを知らせる。同じ番へ送っている間は口を呼ばない（画面の表示に頼らず、ここでも二重に送らない） */
function send(
  ports: BoardPorts,
  running: Running,
  inFlight: Set<string>,
  dispatch: (action: ScreenAction) => void,
  loop: string,
  request: SendRequest,
  item?: Item,
): void {
  const key = flightKey(loop, request);
  if (inFlight.has(key)) {
    return;
  }
  inFlight.add(key);
  dispatch({ type: "sent", loop, request });
  const from = item && itemKey(item);
  const settle = (result: SendResult): void => {
    inFlight.delete(key);
    dispatch({ type: "replied", loop, request, result, item: from });
  };
  ports.answers
    .send(loop, request)
    .catch(() => "failed" as const)
    .then(async (result) => {
      await refreshed(ports, running, dispatch, result).finally(() => {
        settle(result);
      });
    })
    .catch(() => {
      inFlight.delete(key);
    });
}

export function boardSession(ports: BoardPorts): BoardSession {
  const inFlight = new Set<string>();
  const changing = new Set<string>();
  const adding = new Set<string>();
  const flying: Flights = new Map();
  const videos: VideoFlights = { sending: new Set(), watching: new Map() };
  const running = idle(ports);
  const making: Set<string> = new Set();
  const videoDeps = (dispatch: (action: ScreenAction) => void) => {
    const { changes: sink, source, clock } = ports;
    const finished = () => {
      showMake(ports, running, dispatch, running.opened());
    };
    return { sink, source, clock, reads: running.reads, opened: () => running.opened(), finished };
  };
  return {
    opening: () => {
      const state = initialState(
        parseRoute(ports.urlHash.read()),
        ports.notifier.permission(),
        ports.answers.enabled(),
        ports.language.current(),
      );
      const sending = { ...state.sending, drafts: ports.prefs.readDrafts() };
      const steering = { ...state.steering, drafts: ports.prefs.readSteers() };
      const talk = { ...NOTHING_SAID, talks: ports.prefs.readTalks() };
      return { ...state, sending, steering, talk, closed: ports.prefs.readClosed() };
    },
    start: (dispatch, current, tick, alertText) => start(ports, running, dispatch, current, tick, alertText),
    read: (dispatch, open) => {
      read(ports, running, dispatch, open);
    },
    askAlerts: (dispatch) => {
      askAlerts(ports, dispatch);
    },
    chooseLanguage: (dispatch, language) => {
      chooseLanguage(ports, running, dispatch, language);
    },
    go: (route) => {
      ports.urlHash.push(formatRoute(route));
    },
    send: (dispatch, loop, request, item) => {
      send(ports, running, inFlight, dispatch, loop, request, item);
    },
    change: (dispatch, change) => {
      const { changes: sink, source, clock } = ports;
      const deps = { sink, source, clock, reads: running.reads, opened: () => running.opened() };
      changePulls(deps, changing, dispatch, change);
    },
    add: (dispatch, addition) => {
      const { steers: sink, source, clock } = ports;
      const deps = { sink, source, clock, reads: running.reads, opened: () => running.opened() };
      addSteering(deps, adding, dispatch, addition);
    },
    talk: (dispatch, ask) => {
      sayTalk(ports.talks, flying, dispatch, ask);
    },
    stopTalk: (dispatch, key) => {
      stopTalk(flying, dispatch, key);
    },
    readConflicts: (dispatch, item) => {
      readConflicts(ports, dispatch, item);
    },
    video: (dispatch, ask) => {
      sendVideo(videoDeps(dispatch), videos, dispatch, ask);
    },
    make: (dispatch, ask) => {
      const attach = (follow: VideoAsk): void => {
        sendVideo(videoDeps(dispatch), videos, dispatch, follow);
      };
      sendMake(makeDeps(ports, running), making, dispatch, ask, attach);
    },
    watchVideo: (dispatch, item) => {
      watchVideo(videoDeps(dispatch), videos, dispatch, item, false).catch(() => {
        running.halt();
      });
    },
    reload: () => {
      ports.urlHash.reload();
    },
    keepDrafts: ports.prefs.writeDrafts,
    keepClosed: ports.prefs.writeClosed,
    keepSteers: ports.prefs.writeSteers,
    keepTalks: ports.prefs.writeTalks,
    now: () => ports.clock.now(),
    offsetMinutes: () => ports.clock.offsetMinutes(),
  };
}
