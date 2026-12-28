import type { LoopBoard } from "@/contract/loop-board.types";

export function seqOf(board: LoopBoard): number {
  return board.seq;
}
