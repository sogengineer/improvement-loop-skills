import type { Board, LoopBoard, Pull, Theme, ThemeConflicts, Turn } from "@/contract/loop-board.types";
import { numberedCount, ownPulls, pullState } from "@/domain/pulls";
import type { Item } from "@/domain/route";
import { themeAt } from "@/domain/scope";

/** 新設: 「任せる」を押した後の様子。resumed は再開を送り、動いたのをまだ見ていない間（流用しない: 送る様子の鍵は、窓の外から押した再開と同じ） */
export type Trust = "none" | "waiting" | "resumed" | "failed";

/** 新設: コンフリクトの解消の窓を開いている間の値（流用しない） */
export type Solving = {
  readonly item: Item;
  readonly trust: Trust;
  readonly conflicts:
    | { readonly load: "reading" }
    | { readonly load: "failed" }
    | { readonly load: "ok"; readonly data: ThemeConflicts };
};

/** 新設: 解消を任せたら何が起きるか。送るのは resume だけ（流用しない: PR の様子とは別の問い） */
export type SolvePlan =
  | { readonly kind: "unreadable" | "turn" | "cleared" | "finished" | "resume" | "stopping" | "working" | "soon" }
  | { readonly kind: "limited"; readonly until: number | null };

const quitOf = (turn: Turn): "theme" | "merge" | "none" =>
  turn.kind === "question" ? turn.question.quit : turn.escalation.quit;

/** GitHub に聞けていない PR と、有無を計算中の PR があるうちは、無くなったと言わない */
function isCleared(theme: Theme, pulls: readonly Pull[]): boolean {
  const state = pullState(theme, pulls);
  const own = ownPulls(theme.prs, pulls);
  const count = numberedCount(theme.prs);
  return (
    state !== "conflict" &&
    state !== "merging" &&
    count > 0 &&
    own.length === count &&
    own.every((pull) => pull.state !== "open" || pull.conflict === "none")
  );
}

const isWorking = (theme: Theme, pulls: readonly Pull[]): boolean =>
  pullState(theme, pulls) === "merging" || theme.prs.some((pr) => pr.checks === "merging");

/** 上から順に当て、最初に当たった行にする */
function planOf({ runner }: LoopBoard, theme: Theme, pulls: readonly Pull[]): SolvePlan {
  const rows: readonly (readonly [boolean, Exclude<SolvePlan["kind"], "limited">])[] = [
    [theme.turns.some((turn) => quitOf(turn) === "merge"), "turn"],
    [isCleared(theme, pulls), "cleared"],
    [runner.canResume, "resume"],
    [runner.state === "finished", "finished"],
    [runner.state === "stopping", "stopping"],
    [isWorking(theme, pulls), "working"],
  ];
  const hit = rows.find(([found]) => found)?.[1];
  if (hit !== undefined) {
    return { kind: hit };
  }
  return runner.state === "limited" ? { kind: "limited", until: runner.resumeAt } : { kind: "soon" };
}

/** 動いたのを見た後で止まれば、再開はもう頼んでいない。任せたままに見せると、止まったループを待たせる */
export function trustSeen(solving: Solving | null, board: Board): Solving | null {
  const loop = board.loops.find((one) => one.key === solving?.item.loop);
  if (solving === null || loop?.kind !== "read") {
    return solving;
  }
  const { canResume } = loop.runner;
  if (solving.trust === "resumed" && !canResume) {
    return { ...solving, trust: "waiting" };
  }
  return solving.trust === "waiting" && canResume ? { ...solving, trust: "none" } : solving;
}

/** pulls はその要求の、PR の表の値 */
export function solvePlan(board: Board, item: Item, pulls: readonly Pull[]): SolvePlan {
  const held = themeAt(board, item);
  return held === null ? { kind: "unreadable" } : planOf(held.loop, held.theme, pulls);
}
