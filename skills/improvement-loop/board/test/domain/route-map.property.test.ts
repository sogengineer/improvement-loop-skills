import fc from "fast-check";
import { describe, expect, it } from "vitest";
import type { StepId } from "@/contract/loop-board.types";
import { type Point, type Rail, type RouteLayout, type Stop, tallRoute, wideRoute } from "@/domain/route-map";
import { loopOf } from "../support/boards";

const ORDER: readonly StepId[] = loopOf("scene7")
  .steps.map((s) => s.id)
  .filter((id) => id !== "intake" && id !== "retro");

const paths = fc
  .array(fc.subarray([...ORDER], { minLength: 1 }), { minLength: 1, maxLength: 6 })
  .map((laps) => laps.flatMap((steps, i) => steps.map((step): Stop => ({ step, lap: i + 1, ahead: false }))));

/** 駅の丸と字が重ならないために要る、駅どうしの間 */
const apart = (a: Point, b: Point, x: number, y: number): boolean =>
  Math.abs(a.x - b.x) >= x || Math.abs(a.y - b.y) >= y;

function overlaps(layout: RouteLayout, x: number, y: number): number {
  return layout.points.flatMap((a, i) => layout.points.slice(i + 1).filter((b) => !apart(a, b, x, y))).length;
}

/** 新設: 画面の字や丸が占める四角（流用しない） */
type Box = { readonly left: number; readonly right: number; readonly top: number; readonly bottom: number };

const LINE = 18;
const RADIUS = 17;

/** 戻る線の字の四角。y は1行目の下端で、右に置くときは2行 */
const labelBox = ({ x, y, beside }: NonNullable<Rail["label"]>): Box => ({
  left: x,
  right: x + (beside ? 150 : 260),
  top: y - LINE,
  bottom: y + (beside ? LINE : 0),
});

/** 駅の丸と、その下の2行分の字 */
const stopBoxes = ({ x, y }: Point): readonly Box[] => [
  { left: x - RADIUS, right: x + RADIUS, top: y - RADIUS, bottom: y + RADIUS },
  { left: x - 44, right: x + 44, top: y + RADIUS, bottom: y + RADIUS + LINE * 2 },
];

const hits = (a: Box, b: Box): boolean => a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom;

const inside = ({ frame, points }: RouteLayout): boolean =>
  points.every((p) => p.x >= 0 && p.x <= frame.width && p.y >= 0 && p.y <= frame.height);

describe("路線図の性質", () => {
  it("回と駅の数を変えても、横の形も縦の形も駅が重ならず枠に収まる", () => {
    fc.assert(
      fc.property(paths, (stops) => {
        const wide = wideRoute(stops, ORDER, 560);
        const tall = tallRoute(stops);
        for (const layout of [wide, tall]) {
          expect(layout.points).toHaveLength(stops.length);
          expect(layout.rails).toHaveLength(stops.length - 1);
          expect(inside(layout)).toBe(true);
        }
        expect(overlaps(wide, 88, 100)).toBe(0);
        expect(overlaps(tall, 30, 40)).toBe(0);
      }),
    );
  });

  it("次の回へ戻る線だけに、回の数の字が付く", () => {
    fc.assert(
      fc.property(paths, (stops) => {
        const labels = wideRoute(stops, ORDER, 560).rails.map((rail) => rail.label?.lap ?? null);
        const turned = stops.slice(1).map((stop, i) => (stop.lap === stops[i]?.lap ? null : stop.lap));
        expect(labels).toEqual(turned);
      }),
    );
  });

  it("次の回へ戻る線は、次の駅へ真上から下りて入る", () => {
    fc.assert(
      fc.property(paths, (stops) => {
        const { points, rails } = wideRoute(stops, ORDER, 560);
        const back = rails.flatMap((rail, i) =>
          rail.label === null ? [] : points.slice(i + 1, i + 2).map((to) => ({ path: rail.path, to })),
        );
        for (const { path, to } of back) {
          expect(path.endsWith(` ${to.x} ${to.y - 36}V${to.y}`)).toBe(true);
        }
      }),
    );
  });

  it("戻る線の字は図の中に収まり、どの駅の丸と字にも重ならない", () => {
    fc.assert(
      fc.property(paths, (stops) => {
        const { frame, points, rails } = wideRoute(stops, ORDER, 560);
        const taken = points.flatMap(stopBoxes);
        const labels = rails.flatMap((rail) => (rail.label === null ? [] : [labelBox(rail.label)]));
        for (const box of labels) {
          expect(box.left >= 0 && box.right <= frame.width && box.top >= 0 && box.bottom <= frame.height).toBe(true);
          expect(taken.filter((other) => hits(box, other))).toEqual([]);
        }
      }),
    );
  });

  it("右に字が収まるときは線の右に置き、収まらないときは戻る線の下に置く", () => {
    const back = (from: StepId) =>
      wideRoute(
        [
          { step: from, lap: 1, ahead: false },
          { step: "implement", lap: 2, ahead: false },
        ],
        ORDER,
        560,
      ).rails[0]?.label?.beside;
    expect(back("check")).toBe(true);
    expect(back("publish")).toBe(false);
  });
});
