import {
  parseConflicts,
  parseLoopBoard,
  parsePulls,
  parseThemeDetail,
  parseThemePulls,
} from "@/contract/loop-board.schema";
import type {
  AnyLoop,
  Board,
  LoopBoard,
  Pulls,
  Theme,
  ThemeConflicts,
  ThemeDetail,
  ThemePulls,
  UnreadableLoop,
} from "@/contract/loop-board.types";
import { type OpenDetail, openDetail, withDetail } from "@/domain/open-detail";
import type { PullFetch } from "@/domain/poll-plan";
import type { Item } from "@/domain/route";
import type { KanbanPulls } from "@/domain/views/kanban.view";
import running from "../fixtures/running-round.board.json";

const files = import.meta.glob<unknown>("../fixtures/scene*.board.json", { eager: true, import: "default" });

export const RAW: ReadonlyMap<string, unknown> = new Map(
  Object.entries(files).map(([path, value]) => [path.replace(/^.*\//, "").replace(/\.board\.json$/, ""), value]),
);

const details = import.meta.glob<unknown>("../fixtures/*.theme.json", { eager: true, import: "default" });

export type DetailName = "returned" | "asking";

/** theme.json の見本を JSON のまま写す（見本そのものは変えない） */
export function rawDetail(name: DetailName): Record<string, unknown> {
  const value: unknown = structuredClone(details[`../fixtures/${name}.theme.json`]);
  if (typeof value !== "object" || value === null || Array.isArray(value)) {
    throw new Error(`見本 ${name} が無い`);
  }
  return Object.fromEntries(Object.entries(value));
}

/** theme.json の見本を形の確かめに通して返す。over は、見本に無い形を作るために差し替える欄 */
export function detailOf(name: DetailName, over: Readonly<Record<string, unknown>> = {}): ThemeDetail {
  const parsed = parseThemeDetail({ ...rawDetail(name), ...over });
  if (parsed.kind !== "ok") {
    throw new Error(`見本 ${name} が形の確かめを通らない: ${parsed.kind}`);
  }
  return parsed.detail;
}

const openPulls = import.meta.glob<unknown>(["../fixtures/open.pull*.json", "../fixtures/open.conflict.json"], {
  eager: true,
  import: "default",
});

/** pulls.json・pull.json の見本を JSON のまま写す */
export function rawPulls(name: "pulls" | "pull"): Record<string, unknown> {
  const value: unknown = structuredClone(openPulls[`../fixtures/open.${name}.json`]);
  if (typeof value !== "object" || value === null || Array.isArray(value)) {
    throw new Error(`見本 open.${name} が無い`);
  }
  return Object.fromEntries(Object.entries(value));
}

/** conflict.json の見本を JSON のまま写す */
export function rawConflicts(): Record<string, unknown> {
  const value: unknown = structuredClone(openPulls["../fixtures/open.conflict.json"]);
  if (typeof value !== "object" || value === null || Array.isArray(value)) {
    throw new Error("見本 open.conflict が無い");
  }
  return Object.fromEntries(Object.entries(value));
}

export function pullsOf(): Pulls {
  const parsed = parsePulls(rawPulls("pulls"));
  if (parsed.kind !== "ok") {
    throw new Error(`見本 open.pulls が形の確かめを通らない: ${parsed.kind}`);
  }
  return parsed.pulls;
}

export function themePullsOf(): ThemePulls {
  const parsed = parseThemePulls(rawPulls("pull"));
  if (parsed.kind !== "ok") {
    throw new Error(`見本 open.pull が形の確かめを通らない: ${parsed.kind}`);
  }
  return parsed.pulls;
}

/** 見本の PR から、差し替えた分だけ並べる。本文の字は形の確かめを通して部分に分ける */
export function themePullsWith(...overs: readonly Readonly<Record<string, unknown>>[]): ThemePulls {
  const raw = rawPulls("pull");
  const seed: unknown = Array.isArray(raw["pulls"]) ? raw["pulls"][0] : null;
  if (typeof seed !== "object" || seed === null) {
    throw new Error("見本 open.pull に PR が無い");
  }
  const parsed = parseThemePulls({ ...raw, pulls: overs.map((over) => ({ ...seed, ...over })) });
  if (parsed.kind !== "ok") {
    throw new Error(`差し替えた open.pull が形の確かめを通らない: ${parsed.kind}`);
  }
  return parsed.pulls;
}

/** conflict.json のファイル1つ */
export const spotWith = (path: string, over: Readonly<Record<string, unknown>> = {}): Record<string, unknown> => ({
  path,
  mine: ["この PR の題"],
  theirs: ["先に入った題"],
  ...over,
});

/** conflict.json を形の確かめに通して返す。PR は何も問題の無い形から差し替える */
export function conflictsOf(
  pulls: readonly Readonly<Record<string, unknown>>[] = [{}],
  over: Readonly<Record<string, unknown>> = {},
): ThemeConflicts {
  const seed = { number: 1, known: true, movedAt: null, files: [spotWith("src/a.ts")], more: 0, documents: 0 };
  const parsed = parseConflicts({
    schema: 2,
    known: true,
    pulls: pulls.map((pull) => ({ ...seed, ...pull })),
    ...over,
  });
  if (parsed.kind !== "ok") {
    throw new Error(`差し替えた conflict.json が形の確かめを通らない: ${parsed.kind}`);
  }
  return parsed.conflicts;
}

export const UNASKED: KanbanPulls = { table: new Map(), pulls: null, pullsLoad: "loading" };

/** GitHub の PR 1つ。開いていて、何も問題の無い形から差し替える */
export const pullWith = (over: Partial<Pulls["pulls"][number]> = {}): Pulls["pulls"][number] => ({
  loop: "k",
  lane: "a",
  repo: "example/ouchi-app",
  number: 1,
  url: "https://github.com/example/ouchi-app/pull/1",
  state: "open",
  draft: false,
  conflict: "none",
  checks: "passed",
  head: "0",
  base: "main",
  approve: null,
  blocked: "refused",
  files: 1,
  openedAt: 1,
  endedAt: null,
  ...over,
});

/** アプリの形の PR。配る側が押せると言い、Approve は要らない所から差し替える */
export const appPullWith = (over: Partial<Pulls["pulls"][number]> = {}): Pulls["pulls"][number] =>
  pullWith({ approve: { needed: false, state: "none", at: null }, blocked: "", ...over });

export type PullRead = "loading" | "heard" | "failed" | "unasked";

/** 開いた要求の中身を、本物の手順で読んだ形。届かない2つは、1回読めた後の読みが届かなかった形 */
export function openAfter(item: Item, pulls: ThemePulls, read: PullRead): OpenDetail | null {
  const opened = openDetail(item, true);
  if (read === "loading") {
    return opened;
  }
  const heard = withDetail(opened, { item, theme: null, pulls: { kind: "ok", pulls } });
  if (read === "heard") {
    return heard;
  }
  const lost: PullFetch =
    read === "failed" ? { kind: "failed" } : { kind: "ok", pulls: { ...pulls, unknown: ["example/ouchi-app"] } };
  return withDetail(heard, { item, theme: null, pulls: lost });
}

/** 記録の PR 1つ */
export const prWith = (over: Partial<Theme["prs"][number]> = {}): Theme["prs"][number] => ({
  number: 1,
  url: "https://github.com/example/ouchi-app/pull/1",
  state: "open",
  checks: "passed",
  order: null,
  after: [],
  ...over,
});

export const NAMES: readonly string[] = [1, 2, 3, 4, 5, 6, 7].map((n) => `scene${String(n)}`);

/** 見本を形の確かめに通して返す。通らなければテストを落とす */
export function boardOf(name: string): Board {
  const parsed = parseLoopBoard(RAW.get(name));
  if (parsed.kind !== "ok") {
    throw new Error(`見本 ${name} が形の確かめを通らない: ${parsed.kind}`);
  }
  return parsed.board;
}

/** 見本の1つ目のループ（今のループ）を返す */
export function loopOf(name: string): LoopBoard {
  const [first] = boardOf(name).loops;
  if (first?.kind !== "read") {
    throw new Error(`見本 ${name} の1つ目が読めるループでない`);
  }
  return first;
}

/** 見本の値を JSON のまま写して一部を差し替える（見本そのものは変えない） */
export function rawCopy(name: string): Record<string, unknown> {
  const value: unknown = structuredClone(RAW.get(name));
  if (typeof value !== "object" || value === null || Array.isArray(value)) {
    throw new Error(`見本 ${name} が無い`);
  }
  return Object.fromEntries(Object.entries(value));
}

export const NOW = boardOf("scene1").now;

export const JST_OFFSET = 540;

/** 好きなループを並べた全体を作る */
export const boardWith = (...loops: readonly AnyLoop[]): Board => ({ schema: 2, now: NOW, loops: [...loops] });

/** ループの欄を一部だけ差し替える。同じレーンの名を持つ別のループも、これで作る */
export const loopWith = (base: LoopBoard, over: Partial<LoopBoard>): LoopBoard => ({ ...base, ...over });

/** ランナーの様子だけを差し替える */
export const runnerWith = (base: LoopBoard, over: Partial<LoopBoard["runner"]>): LoopBoard => ({
  ...base,
  runner: { ...base.runner, ...over },
});

export function unreadableOf(key: string, over: Partial<UnreadableLoop> = {}): UnreadableLoop {
  const { name, repo, project, approve, talks } = loopOf("scene1");
  return { kind: "unreadable", key, name, repo, project, approve, talks, ...over };
}

export function themeOf(loop: LoopBoard, state: Theme["state"]): Theme {
  const found = loop.themes.find((t) => t.state === state);
  if (found === undefined) {
    throw new Error(`見本に ${state} のテーマが無い`);
  }
  return found;
}

/** 追加の指定と次の周へ回す要求の値を持つ見本 */
export function runningRound(): Board {
  const parsed = parseLoopBoard(structuredClone(running));
  if (parsed.kind !== "ok") {
    throw new Error(`見本 running-round が形の確かめを通らない: ${parsed.kind}`);
  }
  return parsed.board;
}

export const rawRunningRound = (): Record<string, unknown> =>
  Object.fromEntries(Object.entries(structuredClone(running)));
