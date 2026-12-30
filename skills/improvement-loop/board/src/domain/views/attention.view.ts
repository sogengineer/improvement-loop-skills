import type { FreeText, LoopBoard, Turn } from "@/contract/loop-board.types";
import { formatRoute, type Item, ROUND_LANE, type Scope } from "@/domain/route";
import { RESTART, type SendRequest } from "@/domain/sending";
import { type LoopTitle, loopTitle } from "@/domain/views/loop-title.view";

/** 新設: 開ける番1つ。周の番は題を持たない（流用しない） */
export type OpenTurn = { readonly item: Item; readonly title: FreeText | null; readonly turn: Turn };

const weight = (turn: Turn): number => (turn.kind === "escalation" ? 0 : 1);

const byUrgency = (a: OpenTurn, b: OpenTurn): number => weight(a.turn) - weight(b.turn) || a.turn.at - b.turn.at;

/** 開く順は周の番が先、次にエスカレーション、問いの順で、同じ種類は古い順 */
export function turnQueue(loops: readonly LoopBoard[]): readonly OpenTurn[] {
  const round = loops.flatMap((loop) =>
    loop.roundTurns.map((turn) => ({ item: { loop: loop.key, lane: ROUND_LANE }, title: null, turn })),
  );
  const themes = loops.flatMap((loop) =>
    loop.themes.flatMap((theme) =>
      theme.turns.map((turn) => ({ item: { loop: loop.key, lane: theme.lane }, title: theme.title, turn })),
    ),
  );
  return [...round.toSorted(byUrgency), ...themes.toSorted(byUrgency)];
}

/** 新設: 頭の行の下の、あなたの対応待ちの行（流用しない） */
export type AttentionView = {
  readonly count: number;
  readonly first: { readonly href: string; readonly title: FreeText | null } | null;
  readonly resume: { readonly loop: string; readonly title: LoopTitle; readonly request: SendRequest } | null;
};

/** loops は loopsIn の並び（新しい順）。再開待ちは先頭の1つから出す */
export function attentionView(loops: readonly LoopBoard[], scope: Scope, offset: number): AttentionView | null {
  const count = loops.reduce((sum, loop) => sum + loop.turns, 0);
  if (count === 0) {
    return null;
  }
  const [first] = turnQueue(loops);
  const stopped = loops.find((loop) => loop.runner.canResume);
  return {
    count,
    first: first === undefined ? null : { href: formatRoute({ scope, item: first.item }), title: first.title },
    resume: stopped === undefined ? null : { loop: stopped.key, title: loopTitle(stopped, offset), request: RESTART },
  };
}
