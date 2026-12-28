import type { FreeText } from "@/contract/loop-board.types";

export function isOutOfScope(reason: FreeText): boolean {
  return reason.mentions("x");
}
