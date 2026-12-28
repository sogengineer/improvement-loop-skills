import type { LoopBoard } from "@/contract/loop-board.types";
import { type Span, spanOf, tenThousands } from "@/domain/durations";
import { isSettled } from "@/domain/views/kanban.view";

const FIGURES_FROM_PRS = 3;

/** 周が閉じて、開いたテーマも番も無いときだけ周の終わりの形にする */
export const isEnded = (board: LoopBoard): boolean =>
  board.round.phase === "closed" && board.turns === 0 && board.themes.every(isSettled);

export type ModelTokens = { readonly model: string; readonly tenThousands: number; readonly share: number };

/** 新設: 周の数字の値（流用しない） */
export type Figures = {
  readonly adopted: number;
  readonly untouched: number;
  readonly percent: number;
  readonly median: Span | null;
  readonly tokens: readonly ModelTokens[];
  readonly asks: number;
  readonly answer: Span;
  readonly restarts: number;
  readonly reschedules: number;
};

/** 新設: 周の数字の見せる形。3件未満は数字を出さず、周の終わりはマージ済みの数をいつも持つ（流用しない） */
export type FiguresView =
  | { readonly kind: "few" }
  | { readonly kind: "some"; readonly figures: Figures }
  | { readonly kind: "final"; readonly merged: number; readonly figures: Figures | null };

function figuresOf({ figures: f }: LoopBoard): Figures | null {
  if (f.prs < FIGURES_FROM_PRS) {
    return null;
  }
  const most = Math.max(1, ...f.tokens.map((t) => t.perPr));
  return {
    adopted: f.adopted,
    untouched: f.untouched,
    percent: Math.round((f.untouched / Math.max(1, f.adopted)) * 100),
    median: f.medianMinutes === null ? null : spanOf(f.medianMinutes),
    tokens: f.tokens.map((t) => ({
      model: t.model,
      tenThousands: tenThousands(t.perPr),
      share: Math.round((t.perPr / most) * 100),
    })),
    asks: f.asks,
    answer: spanOf(f.answerMinutes),
    restarts: f.restarts,
    reschedules: f.reschedules,
  };
}

export function figuresView(board: LoopBoard): FiguresView {
  const figures = figuresOf(board);
  if (isEnded(board)) {
    return { kind: "final", merged: board.themes.filter((theme) => theme.state === "merged").length, figures };
  }
  return figures === null ? { kind: "few" } : { kind: "some", figures };
}
