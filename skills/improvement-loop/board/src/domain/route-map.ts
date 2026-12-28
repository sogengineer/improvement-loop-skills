import type { StepId } from "@/contract/loop-board.types";

/** 新設: 図の枠の大きさ。図の部品が高さを枠の幅から決める（流用しない） */
export type FlowFrame = { readonly width: number; readonly height: number };

/** 新設: 路線図の駅1つ分の位置決めに要る値だけ（流用しない） */
export type Stop = { readonly step: StepId; readonly lap: number; readonly ahead: boolean };

export type Point = { readonly x: number; readonly y: number };

/** 新設: 駅を結ぶ線1本。label は戻った線に添える字の左下の位置。beside は線の右に2行で置く（流用しない） */
export type Rail = {
  readonly path: string;
  readonly ahead: boolean;
  readonly label: (Point & { readonly lap: number; readonly beside: boolean }) | null;
};

/** 新設: 路線図1枚の形。points は駅と同じ並び、rails は i 番目と i+1 番目の駅を結ぶ（流用しない） */
export type RouteLayout = {
  readonly frame: FlowFrame;
  readonly points: readonly Point[];
  readonly rails: readonly Rail[];
};

const SIDE = 44;
const TOP = 18;
const LAP_HEIGHT = 134;
const BOTTOM = 76;
const TURN_OUT = 38;
const TURN_DOWN = 88;
const BESIDE_WIDTH = 150;
const BESIDE_GAP = 12;
const BESIDE_DOWN = 38;
const BELOW_WIDTH = 260;
const BELOW_GAP = 14;
const BELOW_DOWN = 17;
const CORNER = 10;
const TALL_WIDTH = 320;
const TALL_SIDE = 16;
const TALL_TOP = 20;
const TALL_ROW = 44;
const TALL_LAP = 28;
const TALL_BOTTOM = 22;

function pairs<A>(items: readonly A[]): readonly (readonly [A, A])[] {
  return items.slice(1).flatMap((item, i) => items.slice(i, i + 1).map((before) => [before, item] as const));
}

type Placed = Stop & Point;

/** 右に字が収まれば線の右、収まらなければ戻る線の下。下の字は図の右の端から出ないように寄せる */
function backLabel(a: Placed, b: Placed, width: number): Rail["label"] {
  const beside = a.x + TURN_OUT + BESIDE_GAP;
  if (width - beside >= BESIDE_WIDTH) {
    return { x: beside, y: a.y + BESIDE_DOWN, lap: b.lap, beside: true };
  }
  const below = Math.min(b.x + BELOW_GAP, width - BELOW_WIDTH);
  return { x: below, y: a.y + TURN_DOWN + BELOW_DOWN, lap: b.lap, beside: false };
}

/** 戻る線は、右へ出て下へ折れ、次の行の駅へ真上から入る */
function wideBack(a: Placed, b: Placed, width: number): Rail {
  const x1 = a.x + TURN_OUT;
  const y1 = a.y + TURN_DOWN;
  const path = [
    `M${a.x} ${a.y}H${x1 - CORNER}Q${x1} ${a.y} ${x1} ${a.y + CORNER}`,
    `V${y1 - CORNER}Q${x1} ${y1} ${x1 - CORNER} ${y1}`,
    `H${b.x + CORNER}Q${b.x} ${y1} ${b.x} ${y1 + CORNER}V${b.y}`,
  ].join("");
  return { path, ahead: false, label: backLabel(a, b, width) };
}

function wideRail([a, b]: readonly [Placed, Placed], width: number): Rail {
  return a.lap === b.lap ? { path: `M${a.x} ${a.y}H${b.x}`, ahead: b.ahead, label: null } : wideBack(a, b, width);
}

/** 横の形。駅の横の位置はステップの種類で決め、回が替われば下の行へ降りる */
export function wideRoute(stops: readonly Stop[], order: readonly StepId[], width: number): RouteLayout {
  const gap = (width - SIDE * 2) / Math.max(1, order.length - 1);
  const placed = stops.map((stop) => ({
    ...stop,
    x: SIDE + order.indexOf(stop.step) * gap,
    y: TOP + (stop.lap - 1) * LAP_HEIGHT,
  }));
  return {
    frame: { width, height: Math.max(TOP, ...placed.map((p) => p.y)) + BOTTOM },
    points: placed.map(({ x, y }) => ({ x, y })),
    rails: pairs(placed).map((pair) => wideRail(pair, width)),
  };
}

function tallRail([a, b]: readonly [Placed, Placed]): Rail {
  if (a.x === b.x) {
    return { path: `M${a.x} ${a.y}V${b.y}`, ahead: b.ahead, label: null };
  }
  const middle = (a.y + b.y) / 2;
  const path = [
    `M${a.x} ${a.y}V${middle - CORNER}Q${a.x} ${middle} ${a.x + CORNER} ${middle}`,
    `H${b.x - CORNER}Q${b.x} ${middle} ${b.x} ${middle + CORNER}V${b.y}`,
  ].join("");
  return { path, ahead: false, label: null };
}

/** 縦の形。上から順に1行に1駅で、回が替われば右へずれる */
export function tallRoute(stops: readonly Stop[]): RouteLayout {
  const placed = stops.map((stop, i) => ({
    ...stop,
    x: TALL_SIDE + (stop.lap - 1) * TALL_LAP,
    y: TALL_TOP + i * TALL_ROW,
  }));
  return {
    frame: { width: TALL_WIDTH, height: Math.max(TALL_TOP, ...placed.map((p) => p.y)) + TALL_BOTTOM },
    points: placed.map(({ x, y }) => ({ x, y })),
    rails: pairs(placed).map(tallRail),
  };
}
