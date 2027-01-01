import type { AnswerSink } from "@/application/ports/answer-sink.port";
import type { BoardSource } from "@/application/ports/board-source.port";
import type { ChangeSink, MakeSink, VideoSink } from "@/application/ports/change-sink.port";
import type { Clock } from "@/application/ports/clock.port";
import type { LanguageChoice } from "@/application/ports/language.port";
import type { Location } from "@/application/ports/location.port";
import type { AlertNote, AlertText, Notifier } from "@/application/ports/notifier.port";
import type { Prefs } from "@/application/ports/prefs.port";
import type { SteerSink } from "@/application/ports/steer-sink.port";
import type { TalkSink } from "@/application/ports/talk-sink.port";
import type {
  ChangeResult,
  MakeReply,
  SendResult,
  SteerResult,
  TalkReply,
  VideoReply,
} from "@/contract/loop-board.types";
import type { AlertPermission } from "@/domain/alert-permission";
import type { Change } from "@/domain/changes";
import type { Language } from "@/domain/language";
import type { MakeAsk } from "@/domain/make";
import type {
  BoardFetch,
  ConflictsFetch,
  DetailFetch,
  MakeFetch,
  PullFetch,
  PullsFetch,
  VideoFetch,
} from "@/domain/poll-plan";
import type { Item } from "@/domain/route";
import type { SendRequest } from "@/domain/sending";
import type { Addition } from "@/domain/steering";
import type { TalkAsk } from "@/domain/talk";
import type { VideoAsk } from "@/domain/video";
import { detailOf } from "./boards";

/** 待つと時刻が進む偽の時計。待ちの間合いを全部残す */
export function fakeClock(start: number): Clock & { readonly waits: number[] } {
  let now = start;
  const waits: number[] = [];
  return {
    waits,
    now: () => now,
    offsetMinutes: () => 540,
    wait: (ms) => {
      waits.push(ms);
      now += ms;
      return Promise.resolve();
    },
  };
}

/** 開いた要求の中身を返す偽の口。既定は、3回目まで戻って PR ができた見本 */
const returnedDetail = (_item: Item): DetailFetch => ({ kind: "ok", detail: detailOf("returned") });

/** 決めた順に答える偽の取りに行き口。答えが尽きたら最後の答えを繰り返す。中身を取った要求は残す */
export function fakeSource(
  boards: readonly BoardFetch[],
  detail: (item: Item) => DetailFetch = returnedDetail,
  pulls: PullsFetch = { kind: "failed" },
  themePulls: PullFetch = { kind: "failed" },
  conflicts: ConflictsFetch = { kind: "failed" },
  videos: readonly VideoFetch[] = [],
  makes: MakeFetch = { kind: "failed" },
): BoardSource & {
  readonly made: () => number;
  readonly videosFor: Item[];
  readonly asked: () => number;
  readonly themed: Item[];
  readonly pulled: () => number;
  readonly pulledFor: Item[];
  readonly conflictsFor: Item[];
} {
  let i = 0;
  let listed = 0;
  const themed: Item[] = [];
  const pulledFor: Item[] = [];
  const conflictsFor: Item[] = [];
  const videosFor: Item[] = [];
  let madeReads = 0;
  return {
    made: () => madeReads,
    fetchMake: () => {
      madeReads += 1;
      return Promise.resolve(makes);
    },
    videosFor,
    fetchVideoJobs: (item) => {
      videosFor.push(item);
      return Promise.resolve(videos[Math.min(videosFor.length - 1, videos.length - 1)] ?? { kind: "failed" });
    },
    asked: () => i,
    themed,
    pulled: () => listed,
    pulledFor,
    conflictsFor,
    fetchConflicts: (item) => {
      conflictsFor.push(item);
      return Promise.resolve(conflicts);
    },
    fetchPulls: () => {
      listed += 1;
      return Promise.resolve(pulls);
    },
    fetchThemePulls: (item) => {
      pulledFor.push(item);
      return Promise.resolve(themePulls);
    },
    fetchTheme: (item) => {
      themed.push(item);
      return Promise.resolve(detail(item));
    },
    fetchBoard: () => Promise.resolve(boards[Math.min(i++, boards.length - 1)] ?? { kind: "failed" }),
  };
}

/** URL と Esc の偽の口。push すると onChange の聞き手に知らせる */
export function fakeLocation(start: string): Location & {
  readonly pushed: string[];
  readonly reloaded: () => number;
  escape: () => void;
  change: (hash: string) => void;
  show: (next: boolean) => void;
} {
  let hash = start;
  let visible = true;
  let reloads = 0;
  const pushed: string[] = [];
  const changeListeners = new Set<(hash: string) => void>();
  const escapeListeners = new Set<() => void>();
  const change = (next: string): void => {
    hash = next;
    for (const l of changeListeners) {
      l(next);
    }
  };
  return {
    pushed,
    reloaded: () => reloads,
    reload: () => {
      reloads += 1;
    },
    read: () => hash,
    visible: () => visible,
    show: (next) => {
      visible = next;
    },
    push: (next) => {
      pushed.push(next);
      change(next);
    },
    onChange: (listener) => {
      changeListeners.add(listener);
      return () => changeListeners.delete(listener);
    },
    onEscape: (listener) => {
      escapeListeners.add(listener);
      return () => escapeListeners.delete(listener);
    },
    escape: () => {
      for (const l of escapeListeners) {
        l();
      }
    },
    change,
  };
}

/** 保存の偽の口。知らせた番はループごとに持ち、2つの監視で分け合える。下書きと開閉は読み込み直しをまたぐ */
export function fakePrefs(alerted: Map<string, readonly string[]> = new Map()): Prefs & {
  readonly alerted: Map<string, readonly string[]>;
} {
  let drafts: ReturnType<Prefs["readDrafts"]> = {};
  let closed: readonly string[] = [];
  let steers: ReturnType<Prefs["readSteers"]> = {};
  let talks: ReturnType<Prefs["readTalks"]> = {};
  let language: Language | null = null;
  return {
    alerted,
    readClosed: () => closed,
    writeClosed: (ids) => {
      closed = ids;
    },
    readDrafts: () => drafts,
    writeDrafts: (next) => {
      drafts = next;
    },
    readSteers: () => steers,
    writeSteers: (next) => {
      steers = next;
    },
    readTalks: () => talks,
    writeTalks: (next) => {
      talks = next;
    },
    readLanguage: () => language,
    writeLanguage: (next) => {
      language = next;
    },
    readAlerted: (loop) => alerted.get(loop) ?? [],
    writeAlerted: (loop, keys) => {
      alerted.set(loop, keys);
    },
  };
}

/** 画面の言語の偽の口。試験の期待する字は日本語なので、既定は日本語 */
export function fakeLanguage(start: Language = "ja"): LanguageChoice & { readonly chosen: Language[] } {
  let current = start;
  const chosen: Language[] = [];
  return {
    chosen,
    current: () => current,
    choose: (next) => {
      current = next;
      chosen.push(next);
    },
  };
}

/** 許可の状態を持つ偽の通知の口。出した通知と、押された扱いにする関数を残す */
export function fakeNotifier(
  start: AlertPermission = "granted",
  answer: AlertPermission = start,
): Notifier & {
  readonly shown: AlertNote[];
  readonly open: (index: number) => void;
  set: (next: AlertPermission) => void;
  requests: number;
} {
  let current = start;
  const shown: AlertNote[] = [];
  const openers: (() => void)[] = [];
  const self = {
    shown,
    requests: 0,
    open: (index: number) => {
      openers[index]?.();
    },
    set: (next: AlertPermission) => {
      current = next;
    },
    permission: () => current,
    request: () => {
      self.requests += 1;
      current = answer;
      return Promise.resolve(current);
    },
    show: (note: AlertNote, onOpen: () => void) => {
      shown.push(note);
      openers.push(onOpen);
    },
  };
  return self;
}

export const FAKE_ALERT_TEXT: AlertText = {
  title: "題",
  body: (loop, count) => `${loop.kind === "named" ? loop.name : loop.kind}:${String(count)}`,
};

/** 決めた返りを返す偽の送る口。送った中身を全部残す */
export function fakeAnswerSink(
  reply: SendResult | Promise<SendResult> = "failed",
  enabled = false,
): AnswerSink & {
  readonly sent: { loop: string; request: SendRequest }[];
  readonly reply: (next: SendResult) => void;
} {
  const sent: { loop: string; request: SendRequest }[] = [];
  let answer = reply;
  return {
    sent,
    reply: (next) => {
      answer = next;
    },
    enabled: () => enabled,
    send: (loop, request) => {
      sent.push({ loop, request });
      return Promise.resolve(answer);
    },
  };
}

/** 決めた返りを返す偽の書く口。送った中身を全部残す */
export function fakeChangeSink(
  reply: ChangeResult | Promise<ChangeResult> = "recorded",
  videoReply: (ask: VideoAsk) => Promise<VideoReply> = () => Promise.resolve({ kind: "recorded" }),
  makeReply: (ask: MakeAsk) => Promise<MakeReply> = () => Promise.resolve({ kind: "recorded" }),
): ChangeSink &
  VideoSink &
  MakeSink & { readonly sent: Change[]; readonly videoAsked: VideoAsk[]; readonly makeAsked: MakeAsk[] } {
  const makeAsked: MakeAsk[] = [];
  const sent: Change[] = [];
  const videoAsked: VideoAsk[] = [];
  return {
    sent,
    videoAsked,
    makeAsked,
    make: (ask) => {
      makeAsked.push(ask);
      return makeReply(ask);
    },
    video: (ask) => {
      videoAsked.push(ask);
      return videoReply(ask);
    },
    send: (change) => {
      sent.push(change);
      return Promise.resolve(reply);
    },
  };
}

/** 決めた返りを返す偽の追加の口。送った中身を全部残す */
export function fakeSteerSink(
  reply: SteerResult | Promise<SteerResult> = "recorded",
): SteerSink & { readonly added: Addition[] } {
  const added: Addition[] = [];
  return {
    added,
    add: (addition) => {
      added.push(addition);
      return Promise.resolve(reply);
    },
  };
}

/** 返すまで待つ偽の会話の口。送った物と止めた回数を残し、返りは呼んだ順の番号で返す */
export function fakeTalkSink(): TalkSink & {
  readonly asked: TalkAsk[];
  readonly stopped: number[];
  readonly reply: (call: number, reply: TalkReply) => void;
  readonly fail: (call: number) => void;
} {
  const asked: TalkAsk[] = [];
  const stopped: number[] = [];
  const calls: { resolve: (reply: TalkReply) => void; reject: (error: Error) => void }[] = [];
  return {
    asked,
    stopped,
    reply: (call, reply) => calls[call]?.resolve(reply),
    fail: (call) => calls[call]?.reject(new Error("x")),
    talk: (ask) => {
      const at = asked.push(ask) - 1;
      const reply = new Promise<TalkReply>((resolve, reject) => {
        calls.push({ resolve, reject });
      });
      return {
        reply,
        stop: () => {
          stopped.push(at);
        },
      };
    },
  };
}
