import type { AnyLoop, Board, LoopBoard } from "@/contract/loop-board.types";
import { formatClock } from "@/domain/durations";
import { formatRoute, keptView, type Route, type Scope, viewOf } from "@/domain/route";
import { isPast, loopsIn, newestFirst, projectHeads } from "@/domain/scope";
import { goingCount } from "@/domain/views/kanban.view";
import { type LoopTitle, loopTitle } from "@/domain/views/loop-title.view";

/** 新設: 左の一覧のループの様子。言葉は ui-labels が持つ（流用しない） */
export type NavStatus =
  | { readonly kind: "running"; readonly count: number }
  | { readonly kind: "limited"; readonly clock: string | null }
  | { readonly kind: "unreadable" | "intake" | "idle" | "finished" | "halted" | "stopping" | "stalled" | "down" };

/** 新設: 左の一覧のループ1行（流用しない） */
export type NavLoop = {
  readonly key: string;
  readonly href: string;
  readonly title: LoopTitle;
  readonly repo: string | null;
  readonly round: number | null;
  readonly status: NavStatus;
  readonly turns: number;
  readonly selected: boolean;
};

/** 新設: 左の一覧のプロジェクト1つ分。前のループは別に畳む（流用しない） */
export type NavProject = {
  readonly id: string;
  readonly name: string;
  readonly href: string;
  readonly selected: boolean;
  readonly open: boolean;
  readonly turns: number;
  readonly loops: readonly NavLoop[];
  readonly past: { readonly loops: readonly NavLoop[]; readonly turns: number; readonly selected: boolean };
};

/** 新設: 左の一覧の全部（流用しない） */
export type NavView = {
  readonly all: { readonly href: string; readonly count: number; readonly selected: boolean };
  readonly projects: readonly NavProject[];
};

function statusOf(loop: LoopBoard, offset: number): NavStatus {
  const { state, running, resumeAt } = loop.runner;
  switch (state) {
    case "working":
      return loop.round.phase === "intake" ? { kind: "intake" } : { kind: "running", count: running };
    case "limited":
      return { kind: "limited", clock: resumeAt === null ? null : formatClock(resumeAt, offset) };
    case "idle":
    case "finished":
    case "halted":
    case "stopping":
    case "stalled":
    case "down":
      return { kind: state };
  }
}

/** 新設: 行を作る間だけ使う値（流用しない） */
type Frame = {
  readonly scope: Scope;
  readonly offset: number;
  readonly manyRepos: boolean;
  readonly view: Route["view"];
};

/** 左の一覧のリンクは、見ている画面を保ち、開いている要求を外す */
const scopeHref = (scope: Scope, view: Route["view"]): string =>
  formatRoute({ scope, item: null, ...viewOf(keptView(view)) });

function rowOf(loop: AnyLoop, { scope, offset, manyRepos, view }: Frame): NavLoop {
  const read = loop.kind === "read" ? loop : null;
  return {
    key: loop.key,
    href: scopeHref({ kind: "loop", key: loop.key }, view),
    title: loopTitle(loop, offset),
    repo: manyRepos ? loop.repo.name : null,
    round: read?.round.number ?? null,
    status: read === null ? { kind: "unreadable" } : statusOf(read, offset),
    turns: read?.turns ?? 0,
    selected: scope.kind === "loop" && scope.key === loop.key,
  };
}

const total = (rows: readonly NavLoop[]): number => rows.reduce((sum, row) => sum + row.turns, 0);

function projectOf(
  board: Board,
  head: AnyLoop,
  closed: readonly string[],
  frameOf: Omit<Frame, "manyRepos">,
): NavProject {
  const { id, name } = head.project;
  const own = newestFirst(board.loops.filter((loop) => loop.project.id === id));
  const frame: Frame = { ...frameOf, manyRepos: new Set(own.map((loop) => loop.repo.id)).size > 1 };
  const { scope, view } = frame;
  const rows = own.map((loop) => ({ past: isPast(loop, board.loops, board.now), row: rowOf(loop, frame) }));
  const current = rows.filter((r) => !r.past).map((r) => r.row);
  const past = rows.filter((r) => r.past).map((r) => r.row);
  return {
    id,
    name,
    href: scopeHref({ kind: "project", id }, view),
    selected: scope.kind === "project" && scope.id === id,
    open: !closed.includes(id),
    turns: total(current),
    loops: current,
    past: { loops: past, turns: total(past), selected: past.some((row) => row.selected) },
  };
}

/** プロジェクトは、いちばん新しいループの始まりが新しい順に並ぶ */
export function navView(
  board: Board,
  scope: Scope,
  closed: readonly string[],
  offset: number,
  view?: Route["view"],
): NavView {
  const count = goingCount(loopsIn(board, { kind: "all" }));
  return {
    all: { href: scopeHref({ kind: "all" }, view), count, selected: scope.kind === "all" },
    projects: projectHeads(board).map((head) => projectOf(board, head, closed, { scope, offset, view })),
  };
}
