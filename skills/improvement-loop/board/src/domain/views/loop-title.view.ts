import type { AnyLoop } from "@/contract/loop-board.types";
import { formatClock, formatDay } from "@/domain/durations";

/** 新設: ループの呼び方。名が無ければ始めた時刻で呼ぶ。言葉は ui-labels が持つ（流用しない） */
export type LoopTitle =
  | { readonly kind: "named"; readonly name: string }
  | { readonly kind: "started"; readonly day: string; readonly clock: string }
  | { readonly kind: "notStarted" }
  | { readonly kind: "untitled" };

export function loopTitle(loop: AnyLoop, offset: number): LoopTitle {
  if (loop.name !== null) {
    return { kind: "named", name: loop.name };
  }
  if (loop.kind === "unreadable") {
    return { kind: "untitled" };
  }
  return loop.startedAt === null
    ? { kind: "notStarted" }
    : { kind: "started", day: formatDay(loop.startedAt, offset), clock: formatClock(loop.startedAt, offset) };
}
