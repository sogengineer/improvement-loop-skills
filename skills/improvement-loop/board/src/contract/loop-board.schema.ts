import { z } from "zod";
import { FreeText } from "./free-text";
import { bodyParts } from "./pr-body";

z.config({ jitless: true });

export const SCHEMA = 2;

const free = z.string().transform((s) => new FreeText(s));
const freeOrNull = z
  .string()
  .nullable()
  .transform((s) => (s === null ? null : new FreeText(s)));

/** 外へ出るリンクになる欄なので、https と http のほか（javascript: など）は「無い」にする */
const toHttpUrl = (s: string | null): string | null => (s !== null && /^https?:\/\//.test(s) ? s : null);

const int = z.number().int();
const time = int.nullable();

const stepId = z.enum(["intake", "design", "implement", "check", "review", "accept", "publish", "retro"]);
const quit = z.enum(["theme", "merge", "none"]);

const runner = z.object({
  state: z.enum(["finished", "stopping", "halted", "stalled", "down", "working", "limited", "idle"]),
  running: int,
  signalAt: time,
  resumeAt: time,
  why: z.string().nullable(),
  canHalt: z.boolean(),
  canResume: z.boolean(),
});

const question = z.object({
  id: z.string(),
  title: free,
  premise: free,
  choices: z.array(z.object({ id: z.string(), name: free, effect: free })),
  recommended: z.string(),
  why: free,
  quit,
});

const escalation = z.object({
  title: z.string(),
  what: z.string(),
  retry: z.string(),
  tries: int,
  quit,
});

const turnBase = { lane: z.string(), at: int };
const turn = z.discriminatedUnion("kind", [
  z.object({ ...turnBase, kind: z.literal("question"), question, escalation: z.null() }),
  z.object({ ...turnBase, kind: z.literal("escalation"), question: z.null(), escalation }),
]);

const station = z.object({
  step: stepId,
  lap: int,
  state: z.enum(["done", "here", "ahead"]),
  minutes: int.nullable(),
  at: time,
});

const pr = z.object({
  number: int.nullable(),
  url: z.string().nullable().transform(toHttpUrl),
  state: z.enum(["draft", "open", "merged", "closed"]),
  checks: z.enum(["passed", "merging", "failed"]),
  order: int.nullable(),
  after: z.array(int),
});

const forecast = z.union([z.object({ at: int, minutes: z.null() }), z.object({ at: z.null(), minutes: int })]);

const theme = z.object({
  lane: z.string(),
  title: free,
  step: stepId,
  state: z.enum([
    "merged",
    "abandoned",
    "escalated",
    "asking",
    "awaiting_merge",
    "received",
    "paused",
    "running",
    "rescheduled",
    "waiting",
  ]),
  since: int,
  lap: int,
  wakeAt: time,
  forecast: forecast.nullable(),
  turns: z.array(turn),
  received: z.object({ kind: z.enum(["answer", "retry"]), at: int }).nullable(),
  prs: z.array(pr),
  endedAt: time,
  abandonedWhy: freeOrNull,
  human: z.boolean(),
  summary: freeOrNull,
  started: z.boolean(),
  slices: z.object({ done: int, total: int }).nullable(),
  steers: int,
});

const figures = z.object({
  adopted: int,
  prs: int,
  untouched: int,
  medianMinutes: int.nullable(),
  tokens: z.array(z.object({ model: z.string(), perPr: int })),
  asks: int,
  answerMinutes: int,
  restarts: int,
  reschedules: int,
});

const view = z.object({
  startedAt: time,
  round: z.object({ number: int, phase: z.enum(["intake", "themes", "closed"]), since: time }),
  runner,
  turns: int,
  roundTurns: z.array(turn),
  steps: z.array(z.object({ id: stepId, name: z.string(), minutes: int.nullable() })).length(8),
  figures,
  themes: z.array(theme),
  past: z.array(theme),
  deferred: z.array(z.object({ title: free, reconsider: free })),
  queued: z.array(z.object({ name: z.string(), title: free, at: int })),
  nextRound: z.boolean(),
});

const named = z.object({ id: z.string(), name: z.string() });
const approveMode = z.enum(["required", "optional"]);

const rawLoop = z.object({
  key: z.string(),
  name: z.string().nullable(),
  repo: named,
  project: named,
  approve: approveMode,
  talks: z.boolean(),
  view: view.nullable(),
});

/** 読めないループは view が無い。画面が欄の有無で分けなくて済むように、種類を付けて平らにする */
const flatten = ({ view: read, ...head }: z.infer<typeof rawLoop>) =>
  read === null ? { kind: "unreadable" as const, ...head } : { kind: "read" as const, ...head, ...read };

const loop = rawLoop.transform(flatten);

export const boardSchema = z.object({ schema: z.literal(SCHEMA), now: int, loops: z.array(loop) });

const GROUPS = [
  "request",
  "answer",
  "instruction",
  "fix",
  "criteria",
  "slices",
  "notes",
  "changes",
  "checks",
  "left",
  "pull_body",
  "premises",
  "question",
  "fixed",
  "rebutted",
  "failures",
  "severe",
  "findings",
  "minor",
  "clean",
  "met",
  "unmet",
  "pull",
  "refused",
  "steering",
] as const;

const from = z.object({ kind: z.enum(["step", "intake", "you"]), at: int.nullable() });

const group = z.object({
  kind: z.enum(GROUPS),
  from: from.nullable(),
  items: z.array(free),
  count: int,
  more: int,
});

const handoff = z.object({
  who: z.object({ kind: z.enum(["agent", "independent", "machine", "engine"]), models: z.array(z.string()) }),
  received: z.array(group),
  did: z.object({
    count: int.nullable(),
    commits: z.array(free),
    again: z.array(z.object({ why: z.string(), count: int })),
  }),
  sent: z.array(group),
  end: z.enum(["pass", "back", "ask", "abandon"]).nullable(),
  back: z
    .object({
      kind: z.enum(["findings", "check", "criteria", "ci", "precheck", "conflict", "publish", "steering"]),
      count: int,
    })
    .nullable(),
});

const detailShape = z.object({
  schema: z.literal(SCHEMA),
  why: z.array(free),
  criteria: z.array(z.string()).nullable(),
  path: z.array(station),
  handoffs: z.array(handoff),
  steering: z.object({
    items: z.array(z.object({ at: int, text: free, done: z.boolean() })),
    refused: z.enum(["", "unknown", "closed", "publishing", "full", "old_runner"]),
  }),
});

/** ステップから来た物は、自分かそれより前の受け渡しを指す。先を指すと画面の「から」がたどれない */
const pointsBack = (source: z.infer<typeof from> | null, index: number): boolean =>
  source?.kind !== "step" || (source.at !== null && source.at >= 0 && source.at <= index);

/** 道の済みと今の駅に受け渡しが同じ並びで付く。ずれると別の駅の中身を見せる */
function aligned({ path, handoffs }: z.infer<typeof detailShape>): boolean {
  const walked = path.filter((visit) => visit.state !== "ahead").length;
  return (
    handoffs.length === walked &&
    handoffs.every((h, i) => [...h.received, ...h.sent].every((g) => pointsBack(g.from, i)))
  );
}

export const themeDetailSchema = detailShape.refine(aligned).transform(({ criteria, ...detail }) => ({
  ...detail,
  criteria: criteria === null ? null : criteria.map((text) => new FreeText(text)),
  candidates: criteria ?? [],
}));

const BLOCKED = [
  "",
  "refused",
  "closed",
  "moved",
  "queue",
  "draft",
  "busy",
  "conflict",
  "unknown",
  "checks",
  "unapproved",
] as const;

const approval = z.object({ needed: z.boolean(), state: z.enum(["none", "approved", "changed"]), at: time });

const mergeBatch = z.object({
  id: int,
  phase: z.enum(["confirming", "merging", "done", "canceled"]),
  items: z.array(
    z.object({
      loop: z.string(),
      lane: z.string(),
      result: z.enum([...BLOCKED, "merged", "failed", "unsure", "unsent", "partial", "elsewhere"]),
    }),
  ),
  endedAt: time,
});

const pullShape = {
  repo: z.string(),
  number: int,
  url: z.string().transform(toHttpUrl),
  state: z.enum(["open", "merged", "closed"]),
  draft: z.boolean(),
  conflict: z.enum(["none", "found", "unknown"]),
  checks: z.enum(["passed", "failed", "running", "none", "unknown"]),
  head: z.string(),
  base: z.string(),
  approve: approval.nullable(),
  blocked: z.enum(BLOCKED),
  files: int,
  openedAt: int,
  endedAt: time,
};

export const pullsSchema = z.object({
  schema: z.literal(SCHEMA),
  pulls: z.array(z.object({ loop: z.string(), lane: z.string(), ...pullShape })),
  unknown: z.array(z.string()),
  canMerge: z.boolean(),
  merging: mergeBatch.nullable(),
});

const HIDDEN = /<!--[\s\S]*?-->|^[ \t]*(```|~~~)[\s\S]*?^[ \t]*\1/gm;
const NOT_PROSE = /^(?:[#<>|]|!\[|-{3}|https?:)/;

/** 注文の欄に入れて直すので、PR の概要の初めの文だけを字のまま取り出す */
function summaryOf(body: string): string {
  const lines = body.replaceAll(HIDDEN, "").split("\n");
  const line = lines.map((one) => one.trim()).find((one) => one !== "" && !NOT_PROSE.test(one)) ?? "";
  const plain = line.replace(/^(?:[-*+]|\d+\.)\s+/, "").replaceAll("**", "");
  return /^.*?(?:\u3002|\.(?=\s|$))/.exec(plain)?.[0] ?? plain;
}

const pullDetail = z
  .object({
    ...pullShape,
    title: free,
    body: z.string(),
    additions: int,
    deletions: int,
    runs: z.array(z.object({ name: free, state: z.enum(["passed", "failed", "running"]) })),
    video: z.enum(["none", "attached", "partial", "broken"]),
    videoMark: z.string().optional(),
  })
  .transform(({ body, ...pull }) => ({ ...pull, body: bodyParts(body), summary: summaryOf(body) }));

export const themePullsSchema = z.object({
  schema: z.literal(SCHEMA),
  pulls: z.array(pullDetail),
  unknown: z.array(z.string()),
});

const VIDEO_REFUSALS = [
  "notMp4",
  "empty",
  "tooLarge",
  "broken",
  "closed",
  "oldGh",
  "busy",
  "unreadable",
  "noPick",
  "nowPublic",
  "changed",
] as const;

const videoRefusal = z.enum(VIDEO_REFUSALS);

const videoJob = z.object({
  number: int,
  act: z.enum(["attach", "remove"]),
  turn: int,
  working: z.boolean(),
  result: z.enum(["", "done", "partial", "unchanged", "unknown"]),
  others: z.enum(["", "edited", "unchecked"]),
  refused: z.enum(["", ...VIDEO_REFUSALS]),
  said: free,
});

export const videoJobsSchema = z.object({ schema: z.literal(SCHEMA), jobs: z.array(videoJob) });

const videoReview = z.object({ pick: z.string().min(1), name: free, size: int, public: z.boolean() });

const conflictFile = z.object({ path: z.string(), mine: z.array(free), theirs: z.array(free) });

const pullConflicts = z.object({
  number: int,
  known: z.boolean(),
  movedAt: time,
  files: z.array(conflictFile),
  more: int,
  documents: int,
});

export const conflictsSchema = z.object({
  schema: z.literal(SCHEMA),
  known: z.boolean(),
  pulls: z.array(pullConflicts),
});

export type ParsedBoard =
  | { readonly kind: "ok"; readonly board: z.infer<typeof boardSchema> }
  | { readonly kind: "newerSchema" }
  | { readonly kind: "badShape" };

export type ParsedDetail =
  | { readonly kind: "ok"; readonly detail: z.infer<typeof themeDetailSchema> }
  | { readonly kind: "newerSchema" }
  | { readonly kind: "badShape" };

export type ParsedPulls =
  | { readonly kind: "ok"; readonly pulls: z.infer<typeof pullsSchema> }
  | { readonly kind: "newerSchema" }
  | { readonly kind: "badShape" };

export type ParsedThemePulls =
  | { readonly kind: "ok"; readonly pulls: z.infer<typeof themePullsSchema> }
  | { readonly kind: "newerSchema" }
  | { readonly kind: "badShape" };

export type VideoRefusal = z.infer<typeof videoRefusal>;

export type ParsedVideoJobs =
  | { readonly kind: "ok"; readonly jobs: z.infer<typeof videoJobsSchema>["jobs"] }
  | { readonly kind: "newerSchema" }
  | { readonly kind: "badShape" };

/** 新設: 解説動画の送る口の返り。見直しの中身や断った理由を持つ（流用しない: ChangeResult は語だけ） */
export type VideoReply =
  | { readonly kind: "review"; readonly review: z.infer<typeof videoReview> }
  | { readonly kind: "canceled" | "started" | "recorded" }
  | { readonly kind: "refused"; readonly why: VideoRefusal }
  | { readonly kind: "lost"; readonly result: "failed" | "refused" | "unreachable" };

export type ParsedConflicts =
  | { readonly kind: "ok"; readonly conflicts: z.infer<typeof conflictsSchema> }
  | { readonly kind: "newerSchema" }
  | { readonly kind: "badShape" };

const schemaOnly = z.object({ schema: z.number() });

type Versioned<T> =
  | { readonly kind: "ok"; readonly data: T }
  | { readonly kind: "newerSchema" }
  | { readonly kind: "badShape" };

/** 版の違うデータと形の違うデータは描かずに理由だけ返す。全部の口で手順を揃える */
function parseVersioned<S extends z.ZodType>(schema: S, input: unknown): Versioned<z.output<S>> {
  const head = schemaOnly.safeParse(input);
  if (head.success && head.data.schema !== SCHEMA) {
    return { kind: "newerSchema" };
  }
  const parsed = schema.safeParse(input);
  return parsed.success ? { kind: "ok", data: parsed.data } : { kind: "badShape" };
}

/** board.json の形を確かめる唯一の口 */
export function parseLoopBoard(input: unknown): ParsedBoard {
  const read = parseVersioned(boardSchema, input);
  return read.kind === "ok" ? { kind: "ok", board: read.data } : read;
}

/** theme.json の形を確かめる唯一の口 */
export function parseThemeDetail(input: unknown): ParsedDetail {
  const read = parseVersioned(themeDetailSchema, input);
  return read.kind === "ok" ? { kind: "ok", detail: read.data } : read;
}

/** pulls.json の形を確かめる唯一の口 */
export function parsePulls(input: unknown): ParsedPulls {
  const read = parseVersioned(pullsSchema, input);
  return read.kind === "ok" ? { kind: "ok", pulls: read.data } : read;
}

/** pull.json の形を確かめる唯一の口 */
export function parseThemePulls(input: unknown): ParsedThemePulls {
  const read = parseVersioned(themePullsSchema, input);
  return read.kind === "ok" ? { kind: "ok", pulls: read.data } : read;
}

/** video.json の形を確かめる唯一の口 */
export function parseVideoJobs(input: unknown): ParsedVideoJobs {
  const read = parseVersioned(videoJobsSchema, input);
  return read.kind === "ok" ? { kind: "ok", jobs: read.data.jobs } : read;
}

/** conflict.json の形を確かめる唯一の口 */
export function parseConflicts(input: unknown): ParsedConflicts {
  const read = parseVersioned(conflictsSchema, input);
  return read.kind === "ok" ? { kind: "ok", conflicts: read.data } : read;
}

/** 新設: 答え・指示・再開の口の返り。unreachable は応答が無いとき（流用しない: 読む形とは別の口） */
export type SendResult = "recorded" | "gone" | "busy" | "not_started" | "failed" | "refused" | "unreachable";

/** 新設: PR への書く操作の口の返り（流用しない: 語と番号の組が答えの口と違う） */
export type ChangeResult = "recorded" | "started" | "refused" | "closed" | "moved" | "busy" | "failed" | "unreachable";

/** 新設: 追加の指定と、次の周への要求の口の返り（流用しない: 語と番号の組がほかの口と違う） */
export type SteerResult =
  | "recorded"
  | "empty"
  | "long"
  | "unknown"
  | "full"
  | "publishing"
  | "closed"
  | "old_runner"
  | "no_round"
  | "gone"
  | "failed"
  | "refused"
  | "unreachable";

/** 新設: 会話の口が通らなかった語（流用しない: SteerResult と語が違う） */
export type TalkLost = "busy" | "gone" | "failed" | "late" | "refused" | "unreachable";

/** 新設: 会話の口の返り。返事の字は欄へ入れて直し、送り返すので FreeText にしない（流用しない） */
export type TalkReply =
  | {
      readonly kind: "said";
      readonly say: string;
      readonly draft: { readonly title: string; readonly change: string; readonly criteria: readonly string[] };
    }
  | { readonly kind: "lost"; readonly result: TalkLost; readonly why: FreeText | null };

const GUARD_STATUS: readonly number[] = [400, 403, 413, 415];

const SEND_STATUS: ReadonlyMap<Exclude<SendResult, "unreachable">, readonly number[]> = new Map([
  ["recorded", [200]],
  ["gone", [409]],
  ["busy", [409]],
  ["not_started", [500]],
  ["failed", [500]],
  ["refused", GUARD_STATUS],
]);

const CHANGE_STATUS: ReadonlyMap<Exclude<ChangeResult, "unreachable">, readonly number[]> = new Map([
  ["recorded", [200]],
  ["started", [202]],
  ["refused", GUARD_STATUS],
  ["closed", [409]],
  ["moved", [409]],
  ["busy", [409]],
  ["failed", [500]],
]);

const STEER_STATUS: ReadonlyMap<Exclude<SteerResult, "unreachable">, readonly number[]> = new Map([
  ["recorded", [200]],
  ["empty", [400]],
  ["long", [400]],
  ["unknown", [409]],
  ["full", [409]],
  ["publishing", [409]],
  ["closed", [409]],
  ["old_runner", [409]],
  ["no_round", [409]],
  ["gone", [409]],
  ["failed", [500]],
  ["refused", GUARD_STATUS],
]);

const replyBody = z.object({ result: z.string() });

/** 番号と本文の result が合うときだけ受ける。守りの断りは本文が無くても断りとする */
function parseReply<W extends string>(
  table: ReadonlyMap<W, readonly number[]>,
  status: number,
  input: unknown,
): W | "refused" | "failed" {
  const said = replyBody.safeParse(input).data?.result;
  const found = [...table].find(([word, codes]) => word === said && codes.includes(status));
  return found?.[0] ?? (GUARD_STATUS.includes(status) ? "refused" : "failed");
}

/** 答え・指示・再開の口の返りを確かめる唯一の口 */
export function parseSendReply(status: number, input: unknown): SendResult {
  return parseReply(SEND_STATUS, status, input);
}

/** PR への書く操作の口の返りを確かめる唯一の口 */
export function parseChangeReply(status: number, input: unknown): ChangeResult {
  return parseReply(CHANGE_STATUS, status, input);
}

/** 追加の指定と、次の周への要求の口の返りを確かめる唯一の口 */
export function parseSteerReply(status: number, input: unknown): SteerResult {
  return parseReply(STEER_STATUS, status, input);
}

const GONE_STATUS = 404;

const TALK_STATUS: ReadonlyMap<"busy" | "late", readonly number[]> = new Map([
  ["busy", [409]],
  ["late", [504]],
]);

const steerFields = { title: z.string(), change: z.string() };
const talkSaid = z.object({
  say: z.string().refine((s) => s.trim() !== ""),
  draft: z.object({ ...steerFields, criteria: z.array(z.string()) }),
});
const talkWhy = z.object({ why: z.string().refine((s) => s.trim() !== "") });

/** 会話の口の返りを確かめる唯一の口。知らない要求の 404 は本文の語によらず gone */
export function parseTalkReply(status: number, input: unknown): TalkReply {
  const said = status === 200 ? talkSaid.safeParse(input).data : undefined;
  if (said !== undefined) {
    return { kind: "said", ...said };
  }
  const result = status === GONE_STATUS ? "gone" : parseReply(TALK_STATUS, status, input);
  const why = result === "failed" ? talkWhy.safeParse(input).data?.why : undefined;
  return { kind: "lost", result, why: why === undefined ? null : new FreeText(why) };
}

const draftRecord = z.record(z.string(), z.unknown());
const draftEntry = z.object({ choice: z.string(), text: z.string() });
const steerDraftEntry = z.object({ ...steerFields, criteria: z.string() });
const talkEntry = z.object({
  lines: z.array(z.object({ from: z.enum(["human", "ai"]), text: z.string() })),
  input: z.string(),
  before: steerDraftEntry.nullable(),
  mended: z.array(z.enum(["title", "change", "criteria"])),
});

/** 保存してあった書きかけを、形の合う物だけ残す */
function parseEntries<S extends z.ZodType>(entry: S, input: unknown): Record<string, z.output<S>> {
  const entries = Object.entries(draftRecord.safeParse(input).data ?? {}).flatMap(
    ([key, value]): [string, z.output<S>][] => {
      const parsed = entry.safeParse(value);
      return parsed.success ? [[key, parsed.data]] : [];
    },
  );
  return Object.fromEntries(entries);
}

/** 保存してあった書きかけの答え。形の合わない物は捨てる */
export function parseDrafts(input: unknown): Record<string, z.infer<typeof draftEntry>> {
  return parseEntries(draftEntry, input);
}

/** 保存してあった追加の指定の下書き。形の合わない物は捨てる */
export function parseSteerDrafts(input: unknown): Record<string, z.infer<typeof steerDraftEntry>> {
  return parseEntries(steerDraftEntry, input);
}

/** 保存してあった会話。途中の1つが欠けると話がつながらないので、形が1つでも違えば全部捨てる */
export function parseTalks(input: unknown): Record<string, z.infer<typeof talkEntry>> {
  return z.record(z.string(), talkEntry).safeParse(input).data ?? {};
}

const VIDEO_STATUS: ReadonlyMap<"canceled" | "started" | "recorded" | "failed" | "refused", readonly number[]> =
  new Map([
    ["canceled", [200]],
    ["started", [202]],
    ["recorded", [200]],
    ["failed", [500]],
    ["refused", GUARD_STATUS],
  ]);

const REFUSED_STATUS = 409;

const MADE_WORDS: ReadonlyMap<string, VideoRefusal> = new Map([
  ["stale", "changed"],
  ["attaching", "busy"],
]);
const madeWord = (word: string | undefined): string | undefined => MADE_WORDS.get(word ?? "") ?? word;

/** 解説動画の送る口の返りを確かめる唯一の口。ファイルを選んだ返りだけは、result の無い中身 */
export function parseVideoReply(status: number, input: unknown): VideoReply {
  const review = status === 200 ? videoReview.safeParse(input).data : undefined;
  if (review !== undefined) {
    return { kind: "review", review };
  }
  const why =
    status === REFUSED_STATUS
      ? videoRefusal.safeParse(madeWord(replyBody.safeParse(input).data?.result)).data
      : undefined;
  if (why !== undefined) {
    return { kind: "refused", why };
  }
  const result = parseReply(VIDEO_STATUS, status, input);
  return result === "failed" || result === "refused" ? { kind: "lost", result } : { kind: result };
}

const words = z.array(z.string()).nullable();
const wordOrNull = z.string().nullable();

const orderShape = z.object({
  audience: z.object({ who: wordOrNull, knows: words }),
  message: wordOrNull,
  include: z.array(z.object({ id: z.string(), text: z.string() })).nullable(),
  avoid: words,
  title: wordOrNull,
  voice: z.object({ speaker: z.string(), name: z.string() }).nullable(),
  speed: z.number().nullable(),
  example: wordOrNull,
  note: wordOrNull,
});

/** 作る側のエージェントが書いた並びは形が崩れうるので、崩れた並びだけを無いことにする */
const listed = <S extends z.ZodType>(item: S) => z.array(item).nullable().catch(null);

const madeNotes = z.object({
  decisions: listed(z.object({ field: z.string(), value: free, why: free })),
  differences: listed(z.object({ field: z.string(), asked: free, did: free, why: free })),
  scenes: listed(z.object({ ["start_sec"]: z.number(), caption: free })),
  unchecked: listed(free),
});

const makeProgress = z.object({
  step: z.enum(["reading", "script", "voice", "drawing", "rendering"]),
  startedAt: int,
});

const makeJob = z.object({
  id: z.string(),
  head: z.string(),
  loop: z.string(),
  repo: z.string(),
  number: int,
  order: orderShape,
  failure: z.object({ kind: z.string(), field: z.string(), message: free, resumable: z.boolean() }).nullable(),
  notes: madeNotes.nullable(),
  progress: makeProgress.nullish(),
});

const voiceList = z.object({
  engine: z.string(),
  voices: z
    .array(z.object({ speaker: z.string(), name: z.string(), license: z.string() }))
    .nullable()
    .transform((list) => list ?? []),
});

export const makeSchema = z.object({
  schema: z.literal(SCHEMA),
  status: z.enum(["idle", "working", "stopped", "remaking", "remakeStopped", "ready"]),
  made: makeJob.nullable(),
  next: makeJob.nullable(),
  last: makeJob.nullable(),
  voices: voiceList,
});

export type ParsedMake =
  | { readonly kind: "ok"; readonly make: z.infer<typeof makeSchema> }
  | { readonly kind: "newerSchema" }
  | { readonly kind: "badShape" };

/** make.json の形を確かめる唯一の口 */
export function parseMake(input: unknown): ParsedMake {
  const read = parseVersioned(makeSchema, input);
  return read.kind === "ok" ? { kind: "ok", make: read.data } : read;
}

const notReady = z.object({
  result: z.literal("not_ready"),
  needs: z.array(z.object({ name: z.string(), fix: z.string() })),
  faults: z
    .array(z.object({ field: z.string(), message: free }))
    .nullable()
    .transform((list) => list ?? []),
});

const voiceReply = z.object({ result: z.enum(["ready", "preparing", "failed"]), why: free, voices: voiceList });

const makeRefusal = z.enum(["busy", "other", "stale", "attaching", "notResumable"]);

/** 新設: 解説動画を作る口の返り。足りない物や声の様子を持つ（流用しない: VideoReply は付ける手順の語） */
export type MakeReply =
  | { readonly kind: "started" | "recorded" }
  | ({ readonly kind: "notReady" } & Omit<z.infer<typeof notReady>, "result">)
  | ({ readonly kind: "voice" } & z.infer<typeof voiceReply>)
  | { readonly kind: "refused"; readonly why: z.infer<typeof makeRefusal> }
  | { readonly kind: "lost"; readonly result: "failed" | "refused" | "unreachable" };

const MAKE_STATUS: ReadonlyMap<"started" | "recorded" | "failed" | "refused", readonly number[]> = new Map([
  ["started", [202]],
  ["recorded", [200]],
  ["failed", [500]],
  ["refused", GUARD_STATUS],
]);

/** 409 の本文は、足りない物の知らせか、断った理由の語 */
function makeConflict(input: unknown): MakeReply | null {
  const missing = notReady.safeParse(input).data;
  if (missing !== undefined) {
    return { kind: "notReady", needs: missing.needs, faults: missing.faults };
  }
  const why = makeRefusal.safeParse(replyBody.safeParse(input).data?.result).data;
  return why === undefined ? null : { kind: "refused", why };
}

/** 解説動画を作る口の返りを確かめる唯一の口 */
export function parseMakeReply(status: number, input: unknown): MakeReply {
  const voice = status === 200 ? voiceReply.safeParse(input).data : undefined;
  if (voice !== undefined) {
    return { kind: "voice", ...voice };
  }
  const conflict = status === REFUSED_STATUS ? makeConflict(input) : null;
  if (conflict !== null) {
    return conflict;
  }
  const result = parseReply(MAKE_STATUS, status, input);
  return result === "failed" || result === "refused" ? { kind: "lost", result } : { kind: result };
}
