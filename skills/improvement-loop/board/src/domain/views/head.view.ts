import type { AnyLoop, Board, LoopBoard } from "@/contract/loop-board.types";
import type { AlertPermission } from "@/domain/alert-permission";
import { formatClock, type Span, spanOf } from "@/domain/durations";
import { formatRoute, type Route, type Scope } from "@/domain/route";
import { inScope, loopsIn } from "@/domain/scope";
import { awaitingCount } from "@/domain/views/done.view";
import { isEnded } from "@/domain/views/figures.view";
import { goingCount, isSettled } from "@/domain/views/kanban.view";
import { type LoopTitle, loopTitle } from "@/domain/views/loop-title.view";
import { steerHref } from "@/domain/views/steer.view";

const MINUTE = 60_000;

export type Line =
  | { readonly kind: "limited"; readonly clock: string | null }
  | { readonly kind: "down"; readonly span: Span | null }
  | { readonly kind: "stalled"; readonly why: string | null }
  | { readonly kind: "ended"; readonly deferred: number }
  | { readonly kind: "nextPr"; readonly clock: string }
  | { readonly kind: "halted" | "stopping" | "intake" | "noQuestions" };

/** 新設: 合図からの長さ。1分未満は「いま」（流用しない） */
export type Ago = { readonly kind: "now" } | { readonly kind: "ago"; readonly span: Span };

/** 新設: ランナーの合図の見せる形。lit は回る光を出すか（流用しない） */
export type PillView = {
  readonly kind: "stopping" | "down" | "limited" | "halted" | "stalled" | "quiet" | "running" | "intake";
  readonly running: number;
  readonly ago: Ago | null;
  readonly lit: boolean;
};

/** 新設: 画面の切り替え1つ分（流用しない） */
export type ViewLink = {
  readonly id: "progress" | "done";
  readonly href: string;
  readonly count: number;
  readonly selected: boolean;
};

/** 新設: 頭の行の見せる形（流用しない） */
export type HeadView = {
  readonly crumb:
    | { readonly kind: "loops" }
    | { readonly kind: "project" }
    | { readonly kind: "name"; readonly name: string };
  readonly title:
    | { readonly kind: "all" }
    | { readonly kind: "name"; readonly name: string }
    | { readonly kind: "loop"; readonly title: LoopTitle };
  readonly round: number | null;
  readonly line: Line | null;
  readonly pill: PillView | null;
  readonly views: readonly ViewLink[];
  readonly steer: string | null;
};

/** 1分に満たない間は長さを出さない（「0分ありません」にしない） */
function signalSpan(loop: LoopBoard, now: number): Span | null {
  const at = loop.runner.signalAt;
  return at === null || now - at < MINUTE ? null : spanOf(Math.floor((now - at) / MINUTE));
}

function runnerLine(loop: LoopBoard, now: number, offset: number): Line | null {
  const { state, resumeAt, why } = loop.runner;
  switch (state) {
    case "limited":
      return { kind: "limited", clock: resumeAt === null ? null : formatClock(resumeAt, offset) };
    case "down":
      return { kind: "down", span: signalSpan(loop, now) };
    case "stalled":
      return { kind: "stalled", why };
    case "halted":
    case "stopping":
      return { kind: state };
    case "working":
    case "idle":
    case "finished":
      return null;
  }
}

function nextPr(loop: LoopBoard, offset: number): Line | null {
  const times = loop.themes.flatMap((theme) =>
    theme.state === "running" && theme.forecast !== null && theme.forecast.at !== null ? [theme.forecast.at] : [],
  );
  return times.length === 0 ? null : { kind: "nextPr", clock: formatClock(Math.min(...times), offset) };
}

function onlyMerges(loop: LoopBoard): boolean {
  const open = loop.themes.filter((theme) => !isSettled(theme));
  return open.length > 0 && open.every((theme) => theme.state === "awaiting_merge");
}

function roundLine(loop: LoopBoard, offset: number): Line | null {
  if (isEnded(loop)) {
    return { kind: "ended", deferred: loop.deferred.length };
  }
  if (loop.round.phase === "intake") {
    return { kind: "intake" };
  }
  if (loop.turns > 0) {
    return null;
  }
  return onlyMerges(loop) ? { kind: "noQuestions" } : nextPr(loop, offset);
}

function agoOf(loop: LoopBoard, now: number): Ago | null {
  const at = loop.runner.signalAt;
  if (at === null) {
    return null;
  }
  return now - at < MINUTE ? { kind: "now" } : { kind: "ago", span: spanOf(Math.floor((now - at) / MINUTE)) };
}

function pillKind(loop: LoopBoard): PillView["kind"] {
  const state = loop.runner.state;
  switch (state) {
    case "working":
      return loop.round.phase === "intake" ? "intake" : "running";
    case "idle":
    case "finished":
      return "quiet";
    case "stopping":
    case "down":
    case "limited":
    case "halted":
    case "stalled":
      return state;
  }
}

const HEAVIEST_FIRST: readonly PillView["kind"][] = ["stalled", "down", "limited", "stopping", "halted"];

/** 2つ以上のループは、動いていれば合計を、どれも動いていなければいちばん重い様子を出す */
function sharedPill(loops: readonly LoopBoard[]): PillView {
  const running = loops.reduce((sum, loop) => sum + loop.runner.running, 0);
  const kinds = loops.map(pillKind);
  if (loops.some((loop) => loop.runner.state === "working")) {
    return { kind: kinds.includes("running") ? "running" : "intake", running, ago: null, lit: true };
  }
  const kind = HEAVIEST_FIRST.find((k) => kinds.includes(k)) ?? "quiet";
  return { kind, running, ago: null, lit: false };
}

export function pillView(loops: readonly LoopBoard[], now: number): PillView | null {
  const [first, ...rest] = loops;
  if (first === undefined) {
    return null;
  }
  if (rest.length > 0) {
    return sharedPill(loops);
  }
  const { running, state } = first.runner;
  return { kind: pillKind(first), running, ago: agoOf(first, now), lit: state === "working" };
}

function mayAsk(loop: LoopBoard): boolean {
  const moving = loop.runner.state === "working" || loop.runner.state === "idle";
  const ahead =
    loop.round.phase === "intake" || loop.themes.some((theme) => !isSettled(theme) && theme.state !== "awaiting_merge");
  return moving && ahead;
}

/** 通知のボタンは、番がまだ無く、この先に番が起きうるときだけ出す。許した後の「通知オン」はいつも出す */
export function offersAlerts(loops: readonly LoopBoard[], permission: AlertPermission): boolean {
  return permission === "granted" || (loops.every((loop) => loop.turns === 0) && loops.some(mayAsk));
}

const EVERYTHING: Pick<HeadView, "crumb" | "title"> = { crumb: { kind: "loops" }, title: { kind: "all" } };

/** 範囲の指す物が無いときは、すべての形にする。画面は知らせを別に出す */
function namesOf(found: AnyLoop | undefined, scope: Scope, offset: number): Pick<HeadView, "crumb" | "title"> {
  if (found === undefined) {
    return EVERYTHING;
  }
  switch (scope.kind) {
    case "all":
      return EVERYTHING;
    case "project":
      return { crumb: { kind: "project" }, title: { kind: "name", name: found.project.name } };
    case "loop":
      return {
        crumb: { kind: "name", name: found.project.name },
        title: { kind: "loop", title: loopTitle(found, offset) },
      };
  }
}

function viewsOf(board: Board, scope: Scope, view: Route["view"]): readonly ViewLink[] {
  const going = goingCount(loopsIn(board, scope));
  return [
    { id: "progress", href: formatRoute({ scope, item: null }), count: going, selected: view === undefined },
    {
      id: "done",
      href: formatRoute({ scope, view: "done", item: null }),
      count: awaitingCount(board, scope),
      selected: view === "done",
    },
  ];
}

export function headView(board: Board, scope: Scope, offset: number, view?: Route["view"]): HeadView {
  const found = board.loops.find((loop) => inScope(loop, scope));
  const loops = loopsIn(board, scope);
  const chosen = scope.kind === "loop" ? loops[0] : undefined;
  return {
    ...namesOf(found, scope, offset),
    round: chosen?.round.number ?? null,
    line: chosen === undefined ? null : (runnerLine(chosen, board.now, offset) ?? roundLine(chosen, offset)),
    pill: pillView(loops, board.now),
    views: viewsOf(board, scope, view),
    steer: steerHref(board, scope),
  };
}
