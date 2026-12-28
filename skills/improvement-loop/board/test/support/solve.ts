import type { Board, LoopBoard, Pulls, Theme, Turn } from "@/contract/loop-board.types";
import type { Item } from "@/domain/route";
import { appPullWith, boardOf, boardWith, loopOf, loopWith, prWith, RAW, runnerWith, themeOf } from "./boards";

export const REPO = "example/ouchi-app";
export const urlOf = (number: number, repo = REPO): string => `https://github.com/${repo}/pull/${String(number)}`;

const seed = loopOf("scene2");
const idle = runnerWith(seed, { state: "idle", canResume: false, resumeAt: null });
const merged = themeOf(seed, "awaiting_merge");

/** マージ待ちの要求1つ。番号ごとに記録の PR を持ち、対応待ちは持たない */
export const waiting = (lane: string, ...numbers: readonly number[]): Theme => ({
  ...merged,
  lane,
  turns: [],
  prs: numbers.map((number) => prWith({ number, url: urlOf(number) })),
});

export const theme = waiting("a", 1);

export const itemOf = (held: Theme = theme): Item => ({ loop: seed.key, lane: held.lane });

/** ランナーの様子と要求を差し替えたループ */
export const loopHolding = (runner: Partial<LoopBoard["runner"]> = {}, ...themes: readonly Theme[]): LoopBoard =>
  loopWith(runnerWith(idle, runner), { themes: themes.length > 0 ? [...themes] : [theme], past: [] });

export const boardHolding = (runner: Partial<LoopBoard["runner"]> = {}, ...themes: readonly Theme[]): Board =>
  boardWith(loopHolding(runner, ...themes));

/** アプリの、コンフリクトのある PR */
export const conflicted = (
  number = 1,
  over: Partial<Pulls["pulls"][number]> = {},
  lane = "a",
): Pulls["pulls"][number] =>
  appPullWith({
    loop: seed.key,
    lane,
    number,
    url: urlOf(number),
    head: `h${String(number)}`,
    conflict: "found",
    blocked: "conflict",
    ...over,
  });

export const pullsWith = (pulls: Pulls["pulls"], over: Partial<Pulls> = {}): Pulls => ({
  schema: 2,
  unknown: [],
  canMerge: true,
  merging: null,
  pulls,
  ...over,
});

/** 取り込みの問いか、テーマの問いの対応待ち */
export function turnWith(quit: "merge" | "theme", lane = theme.lane): Turn {
  const found = seed.themes.flatMap((t) => t.turns).find((turn) => turn.kind === "question");
  if (found?.kind !== "question") {
    throw new Error("見本に問いが無い");
  }
  return { ...found, lane, question: { ...found.question, quit } };
}

/** 予期せぬ停止の対応待ち。quit を差し替える */
export function stoppedWith(quit: "merge" | "theme", lane = theme.lane): Turn {
  const found = [...RAW.keys()]
    .flatMap((name) => boardOf(name).loops)
    .flatMap((loop) => ("themes" in loop ? loop.themes : []))
    .flatMap((held) => held.turns)
    .find((turn) => turn.kind === "escalation");
  if (found?.kind !== "escalation") {
    throw new Error("見本に予期せぬ停止が無い");
  }
  return { ...found, lane, escalation: { ...found.escalation, quit } };
}
