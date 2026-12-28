import type { AnyLoop, Board, LoopBoard, Theme } from "@/contract/loop-board.types";
import type { Item, Scope } from "@/domain/route";

const QUIET_MS = 3 * 24 * 60 * 60_000;

/** 始まりの新しい順に並べるための値。記録が空のループはいちばん新しく、読めないループはいちばん古い */
export function startOrder(loop: AnyLoop): number {
  if (loop.kind === "unreadable") {
    return Number.MIN_SAFE_INTEGER;
  }
  return loop.startedAt ?? Number.MAX_SAFE_INTEGER;
}

export const newestFirst = <T extends AnyLoop>(loops: readonly T[]): readonly T[] =>
  loops.toSorted((a, b) => startOrder(b) - startOrder(a));

/** 合図を1度も出していないループは、始めた時刻から数える */
export function isPast(loop: AnyLoop, all: readonly AnyLoop[], now: number): boolean {
  if (loop.kind === "unreadable" || loop.startedAt === null) {
    return false;
  }
  const { startedAt, repo, themes, runner } = loop;
  const newer = all.some(
    (other) => other.kind === "read" && other.repo.id === repo.id && (other.startedAt ?? 0) > startedAt,
  );
  const done = runner.state === "finished" || now - (runner.signalAt ?? startedAt) >= QUIET_MS;
  return newer && done && themes.every((theme) => theme.state !== "awaiting_merge");
}

/** 範囲がそのループ・プロジェクトを指すか。前のループかどうかは見ない */
export function inScope(loop: AnyLoop, scope: Scope): boolean {
  switch (scope.kind) {
    case "all":
      return true;
    case "project":
      return loop.project.id === scope.id;
    case "loop":
      return loop.key === scope.key;
  }
}

/** 新しい順。前のループも全部入れる。完了の一覧は終わった物を全部出すため */
export function everyLoopIn(board: Board, scope: Scope): readonly LoopBoard[] {
  return newestFirst(board.loops.flatMap((loop) => (loop.kind === "read" && inScope(loop, scope) ? [loop] : [])));
}

/** 新しい順。前のループは、直に選んだときだけ入る */
export function loopsIn(board: Board, scope: Scope): readonly LoopBoard[] {
  const read = everyLoopIn(board, scope);
  return scope.kind === "loop" ? read : read.filter((loop) => !isPast(loop, board.loops, board.now));
}

/** 新設: 範囲の様子。empty はループが1つも無い（流用しない） */
export type ScopeState = "ok" | "empty" | "missing" | "unreadable";

export function scopeState(board: Board, scope: Scope): ScopeState {
  if (board.loops.length === 0) {
    return "empty";
  }
  const found = board.loops.filter((loop) => inScope(loop, scope));
  if (found.length === 0) {
    return "missing";
  }
  return scope.kind === "loop" && found[0]?.kind === "unreadable" ? "unreadable" : "ok";
}

/** プロジェクトごとのいちばん新しいループ。並びは始まりの新しい順 */
export function projectHeads(board: Board): readonly AnyLoop[] {
  const heads = new Map<string, AnyLoop>();
  for (const loop of newestFirst(board.loops)) {
    heads.set(loop.project.id, heads.get(loop.project.id) ?? loop);
  }
  return [...heads.values()];
}

/** 要求と、それを持つループ。前の周の要求も探す */
export function themeAt(board: Board, item: Item): { readonly loop: LoopBoard; readonly theme: Theme } | null {
  const loop = board.loops.find((l) => l.key === item.loop);
  if (loop?.kind !== "read") {
    return null;
  }
  const theme = [...loop.themes, ...loop.past].find((t) => t.lane === item.lane);
  return theme === undefined ? null : { loop, theme };
}
