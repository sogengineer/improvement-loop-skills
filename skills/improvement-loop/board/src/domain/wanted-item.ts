import type { Board } from "@/contract/loop-board.types";
import type { Item, Route } from "@/domain/route";
import { itemKey } from "@/domain/sending";
import { doneItems } from "@/domain/views/done.view";

/** 中身を出す要求。完了で選んでいなければ、前に出していた物を保ち、並びが変わっても中身が入れ替わらないようにする */
export function wantedItem(board: Board | null, route: Route, shown: Item | null): Item | null {
  if (route.item !== null || route.view !== "done" || board === null) {
    return route.item;
  }
  const items = doneItems(board, route.scope);
  const kept = shown !== null && items.some((item) => itemKey(item) === itemKey(shown));
  return kept ? shown : (items[0] ?? null);
}
