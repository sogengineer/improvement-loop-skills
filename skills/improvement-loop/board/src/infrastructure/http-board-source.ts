import type { AnswerSink } from "@/application/ports/answer-sink.port";
import type { BoardSource } from "@/application/ports/board-source.port";
import type { ChangeSink, MakeSink, VideoSink } from "@/application/ports/change-sink.port";
import type { SteerSink } from "@/application/ports/steer-sink.port";
import type { TalkCall, TalkSink } from "@/application/ports/talk-sink.port";
import {
  parseChangeReply,
  parseConflicts,
  parseLoopBoard,
  parseMake,
  parseMakeReply,
  parsePulls,
  parseSendReply,
  parseSteerReply,
  parseTalkReply,
  parseThemeDetail,
  parseThemePulls,
  parseVideoJobs,
  parseVideoReply,
} from "@/contract/loop-board.schema";
import type {
  ChangeResult,
  MakeReply,
  SendResult,
  SteerResult,
  TalkReply,
  VideoReply,
} from "@/contract/loop-board.types";
import type { Change } from "@/domain/changes";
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
import { type Item, ROUND_LANE } from "@/domain/route";
import type { SendRequest } from "@/domain/sending";
import { type Addition, conditionsOf } from "@/domain/steering";
import type { TalkAsk } from "@/domain/talk";
import type { VideoAsk } from "@/domain/video";
import { spokenNow } from "./spoken-language";

const TIMEOUT_MS = 12000;
const PULLS_TIMEOUT_MS = 30000;
const SEND_TIMEOUT_MS = 30000;
const CHANGE_TIMEOUT_MS = 90000;
const TALK_TIMEOUT_MS = 190000;
const CHOOSE_TIMEOUT_MS = 1800000;
const TOKEN_META = 'meta[name="loop-board-answer"]';
const TOKEN_HEADER = "X-Loop-Board-Token";

const withLoop = (path: string, loop: string): string => `${path}?loop=${encodeURIComponent(loop)}`;

/** 始めた時点の言語を付ける。サーバーは付いていなければ日本語で返す */
function inLanguage(url: string): string {
  const language = spokenNow();
  return language === null ? url : `${url}${url.includes("?") ? "&" : "?"}lang=${language}`;
}

/** キャッシュを使わず、時間切れで止める。読めないループは中身の側で分かるので、200 のほかは通信の失敗にする */
async function read<T>(
  url: string,
  parse: (input: unknown) => T,
  timeout = TIMEOUT_MS,
): Promise<T | { readonly kind: "failed" }> {
  try {
    const res = await fetch(url, { cache: "no-store", signal: AbortSignal.timeout(timeout) });
    return res.status === 200 ? parse(await res.json()) : { kind: "failed" };
  } catch {
    return { kind: "failed" };
  }
}

/** アプリは起動のとき、シェルの環境を取り終えるまで（最長10秒）答えないので、TIMEOUT_MS はそれより長い */
const fetchBoard = (): Promise<BoardFetch> => read(inLanguage("board.json"), parseLoopBoard);

const withItem = (path: string, { loop, lane }: Item): string =>
  `${withLoop(path, loop)}&lane=${encodeURIComponent(lane)}`;

const fetchTheme = (item: Item): Promise<DetailFetch> =>
  read(inLanguage(withItem("theme.json", item)), parseThemeDetail);

/** 配る側はリポジトリを8つずつ、1つ5秒まで聞くので、数が多いと TIMEOUT_MS では待てない */
const fetchPulls = (): Promise<PullsFetch> => read("pulls.json", parsePulls, PULLS_TIMEOUT_MS);

/** 同じリポジトリの一覧を聞き終わるのを待ってから、中身を5秒まで聞くので、TIMEOUT_MS では待てないことがある */
const fetchThemePulls = (item: Item): Promise<PullFetch> =>
  read(withItem("pull.json", item), parseThemePulls, PULLS_TIMEOUT_MS);

/** 配る側は PR 1本につき8秒まで調べるので、TIMEOUT_MS では待てないことがある */
const fetchConflicts = (item: Item): Promise<ConflictsFetch> =>
  read(inLanguage(withItem("conflict.json", item)), parseConflicts, PULLS_TIMEOUT_MS);

const fetchVideoJobs = (item: Item): Promise<VideoFetch> => read(withItem("video.json", item), parseVideoJobs);

/** 声の一覧はエンジンに聞くことがあるので、PR の様子と同じだけ待つ */
const fetchMake = (): Promise<MakeFetch> => read("make.json", parseMake, PULLS_TIMEOUT_MS);

export const httpBoardSource: BoardSource = {
  fetchBoard,
  fetchTheme,
  fetchPulls,
  fetchThemePulls,
  fetchConflicts,
  fetchVideoJobs,
  fetchMake,
};

/** 配った index.html にサーバーが埋めた起動ごとの合言葉。無ければ画面からは送らない */
function answerToken(): string | null {
  const content = document.querySelector(TOKEN_META)?.getAttribute("content") ?? "";
  return content === "" ? null : content;
}

/** 送る先の口と本文。欄の名前は配る側が受ける中身と同じで、知らない欄は断られる */
function postOf(request: SendRequest): { readonly path: string; readonly body: object } {
  switch (request.kind) {
    case "answer":
      return {
        path: "answer",
        body: {
          lane: request.lane,
          at: request.at,
          question: request.question,
          choice: request.choice,
          text: request.text,
        },
      };
    case "instruct":
      return {
        path: "instruct",
        body: {
          instruction: request.instruction,
          lane: request.lane,
          ...(request.at === undefined ? {} : { at: request.at }),
        },
      };
    case "restart":
      return { path: "restart", body: {} };
  }
}

/** 合言葉の頭と JSON で送る。応答が無いときと時間切れと、止めたときは拒否になる */
function post(
  url: string,
  token: string,
  body: object,
  timeout = SEND_TIMEOUT_MS,
  stop?: AbortSignal,
): Promise<Response> {
  const limit = AbortSignal.timeout(timeout);
  return fetch(url, {
    method: "POST",
    cache: "no-store",
    headers: { "Content-Type": "application/json", [TOKEN_HEADER]: token },
    body: JSON.stringify(body),
    signal: stop === undefined ? limit : AbortSignal.any([limit, stop]),
  });
}

/** 新設: 送る宛先と本文と待つ長さ、返りの読み方（流用しない: 口ごとに返りの語が違う） */
type Delivery<R> = {
  readonly url: string;
  readonly body: object;
  readonly timeout: number;
  readonly parse: (status: number, input: unknown) => R;
  readonly stop?: AbortSignal;
};

/** 合言葉を付けて送り、返りを契約で確かめる。応答が無いか、通った返りが途中で切れたら、届いたか分からない */
async function deliver<R>({ url, body, timeout, parse, stop }: Delivery<R>): Promise<R | "refused" | "unreachable"> {
  const token = answerToken();
  if (token === null) {
    return "refused";
  }
  try {
    const res = await post(url, token, body, timeout, stop);
    const reply: unknown = await (res.ok ? res.json() : res.json().catch(() => null));
    return parse(res.status, reply);
  } catch {
    return "unreachable";
  }
}

function send(loop: string, request: SendRequest): Promise<SendResult> {
  const { path, body } = postOf(request);
  return deliver({ url: withLoop(path, loop), body, timeout: SEND_TIMEOUT_MS, parse: parseSendReply });
}

export const httpAnswerSink: AnswerSink = { enabled: () => answerToken() !== null, send };

/** PR への書く操作の宛先と本文。欄の名前は配る側が受ける中身と同じで、知らない欄は断られる */
function changeOf(change: Change): { readonly url: string; readonly body: object } {
  switch (change.kind) {
    case "act": {
      const { item, act, pulls } = change;
      return { url: withLoop("pull", item.loop), body: { lane: item.lane, act, pulls } };
    }
    case "merge": {
      const items = change.targets.map(({ item, pulls }) => ({ loop: item.loop, lane: item.lane, pulls }));
      return { url: "merge", body: { items } };
    }
    case "mode":
      return { url: "settings", body: { repo: change.repo, approve: change.approve } };
  }
}

/** draft を外して Approve する1回で、配る側が gh を4回まで呼ぶので、CHANGE_TIMEOUT_MS まで待つ */
const sendChange = (change: Change): Promise<ChangeResult> =>
  deliver({ ...changeOf(change), timeout: CHANGE_TIMEOUT_MS, parse: parseChangeReply });

/** 解説動画の送る口の本文。欄の名前は配る側が受ける中身と同じで、知らない欄は断られる。ファイルの場所は送らない */
const videoBody = (ask: VideoAsk): object => ({
  lane: ask.item.lane,
  act: ask.act,
  number: ask.number,
  pick: ask.act === "attach" || ask.act === "cancel" ? ask.pick : "",
  ...(ask.act === "remove" ? { seen: ask.seen } : {}),
  ...(ask.act === "chooseMade" ? { act: "choose-made", id: ask.id } : {}),
});

/** choose の返りは人がファイルを選び終えるまで来ないので、長く待つ */
const sendVideo = (ask: VideoAsk): Promise<VideoReply> =>
  deliver<VideoReply>({
    url: inLanguage(withLoop("video", ask.item.loop)),
    body: videoBody(ask),
    timeout: ask.act === "choose" ? CHOOSE_TIMEOUT_MS : SEND_TIMEOUT_MS,
    parse: parseVideoReply,
  }).then((got) => (typeof got === "string" ? { kind: "lost", result: got } : got));

/** 解説動画を作る口の本文。欄の名前は配る側が受ける中身と同じで、知らない欄は断られる */
function makeBody(ask: MakeAsk): object {
  const { item, ...rest } = ask;
  switch (rest.act) {
    case "stop":
      return { act: rest.act, id: rest.id };
    default:
      return { lane: item.lane, ...rest };
  }
}

/** 頼む前の点検は3分まで掛かるので、会話と同じだけ待つ */
const sendMake = (ask: MakeAsk): Promise<MakeReply> =>
  deliver<MakeReply>({
    url: inLanguage(withLoop("make", ask.item.loop)),
    body: makeBody(ask),
    timeout: TALK_TIMEOUT_MS,
    parse: parseMakeReply,
  }).then((got) => (typeof got === "string" ? { kind: "lost", result: got } : got));

export const httpChangeSink: ChangeSink & VideoSink & MakeSink = { send: sendChange, video: sendVideo, make: sendMake };

/** 追加の指定と次の周への要求の宛先と本文。欄の名前は配る側が受ける中身と同じで、知らない欄は断られる */
function additionPost(addition: Addition): { readonly url: string; readonly body: object } {
  switch (addition.kind) {
    case "steer":
      return { url: withLoop("steer", addition.item.loop), body: { lane: addition.item.lane, text: addition.text } };
    case "request":
      return { url: withLoop("request", addition.loop), body: { title: addition.title, body: addition.body } };
    case "cancel":
      return { url: withLoop("request", addition.loop), body: { cancel: addition.name } };
  }
}

const add = (addition: Addition): Promise<SteerResult> =>
  deliver({ ...additionPost(addition), timeout: SEND_TIMEOUT_MS, parse: parseSteerReply });

export const httpSteerSink: SteerSink = { add };

/** 会話の本文。次の周の lane は null。欄の名前は配る側が受ける中身と同じ */
function talkBody({ item, talk, draft }: TalkAsk): object {
  const { title, change, criteria } = draft;
  return {
    lane: item.lane === ROUND_LANE ? null : item.lane,
    talk: talk.map(({ from, text }) => ({ from, text })),
    draft: { title, change, criteria: conditionsOf(criteria) },
  };
}

/** 待つ長さは、配る側が切る3分より長くする */
function talk(ask: TalkAsk): TalkCall {
  const stopping = new AbortController();
  const reply = deliver<TalkReply>({
    url: inLanguage(withLoop("talk", ask.item.loop)),
    body: talkBody(ask),
    timeout: TALK_TIMEOUT_MS,
    parse: parseTalkReply,
    stop: stopping.signal,
  }).then((got): TalkReply => (typeof got === "string" ? { kind: "lost", result: got, why: null } : got));
  return {
    reply,
    stop: () => {
      stopping.abort();
    },
  };
}

export const httpTalkSink: TalkSink = { talk };

/** アプリの窓は新しい窓を開けないので、外のブラウザで開くよう配る側に頼む。開けなければ拒否にする */
export async function openOutside(url: string): Promise<void> {
  const token = answerToken();
  if (token === null) {
    throw new Error("open: no token");
  }
  const res = await post("open", token, { url });
  if (res.status !== 200) {
    throw new Error(`open: ${String(res.status)}`);
  }
}
