import fc from "fast-check";
import { describe, expect, it } from "vitest";
import type { LoopBoard, Theme } from "@/contract/loop-board.types";
import { itemKey } from "@/domain/sending";
import { doneItems } from "@/domain/views/done.view";
import { COLUMN_LIMIT, COLUMNS, type ColumnId, kanbanView } from "@/domain/views/kanban.view";
import { boardWith, JST_OFFSET, loopOf, loopWith, UNASKED } from "../support/boards";

const base = loopOf("scene1");
const seed = base.themes[0];

const STATES: readonly Theme["state"][] = [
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
];
const STEPS = base.steps.map((s) => s.id);

const themes = fc.array(
  fc.record({
    state: fc.constantFrom(...STATES),
    step: fc.constantFrom(...STEPS),
    since: fc.nat(),
    started: fc.boolean(),
  }),
  { maxLength: 30 },
);
const loops = fc.array(themes, { minLength: 1, maxLength: 3 });
const unfolded = fc.subarray<ColumnId>([...COLUMNS]);

type Values = Pick<Theme, "state" | "step" | "since" | "started">;

/** どのループも同じレーンの名を持つ */
const loopsOf = (values: readonly (readonly Values[])[]): readonly LoopBoard[] =>
  values.map((own, n) =>
    loopWith(base, {
      key: `k${String(n)}`,
      themes: seed === undefined ? [] : own.map((v, i) => ({ ...seed, ...v, lane: `r1/t${String(i)}` })),
    }),
  );

const isMine = (t: Theme): boolean => t.state === "asking" || t.state === "escalated";

const keyOf = (loop: LoopBoard, theme: Theme): string => JSON.stringify([loop.key, theme.lane]);

describe("カンバンの性質", () => {
  it("どのテーマも、列か完了の一覧の終わった物のどちらかに1回だけ出る。あなたの対応待ちは畳まれない", () => {
    fc.assert(
      fc.property(loops, unfolded, (values, open) => {
        const boards = loopsOf(values);
        const columns = kanbanView(boards, { kind: "all" }, JST_OFFSET, open, UNASKED);
        const shown = columns.flatMap((c) => c.cards.flatMap((card) => (card.kind === "intake" ? [] : [card.key])));
        const byKey = new Map(boards.flatMap((loop) => loop.themes.map((t) => [keyOf(loop, t), t.state] as const)));
        const settled = doneItems(boardWith(...boards), { kind: "all" })
          .map(itemKey)
          .filter((key) => byKey.get(key) !== "awaiting_merge");
        const listed = columns.reduce((sum, c) => sum + c.count, 0);
        const all = boards.reduce((sum, loop) => sum + loop.themes.length, 0);
        const input = new Set(boards.flatMap((loop) => loop.themes.map((theme) => keyOf(loop, theme))));
        expect([...shown, ...settled].filter((key) => !input.has(key))).toEqual([]);
        expect(columns.map((c) => c.id)).toEqual(COLUMNS);
        expect(new Set([...shown, ...settled]).size).toBe(shown.length + settled.length);
        expect(listed + settled.length).toBe(all);
        expect(shown.length + columns.reduce((sum, c) => sum + c.hidden, 0)).toBe(listed);
        for (const loop of boards) {
          for (const mine of loop.themes.filter(isMine)) {
            expect(shown).toContain(keyOf(loop, mine));
          }
        }
        for (const column of columns.filter((c) => c.hidden > 0)) {
          expect(open).not.toContain(column.id);
          expect(column.cards.filter((card) => card.kind !== "intake").length).toBeGreaterThanOrEqual(COLUMN_LIMIT);
        }
      }),
    );
  });
});
