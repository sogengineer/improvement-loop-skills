import type { FreeText } from "@/contract/loop-board.types";

export function matches(title: FreeText, query: string): boolean {
  return title.mentions(query);
}
