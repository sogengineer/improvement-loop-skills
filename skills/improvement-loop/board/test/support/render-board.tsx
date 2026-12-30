import { render } from "@testing-library/react";
import { initialState } from "@/application/screen-state";
import type { BoardSession } from "@/application/use-cases/board-session.use-case";
import type { Board, Pulls } from "@/contract/loop-board.types";
import type { AlertPermission } from "@/domain/alert-permission";
import type { OpenDetail } from "@/domain/open-detail";
import { type Item, type Route, type Scope, viewOf } from "@/domain/route";
import { BoardRoot } from "@/interface/app/BoardRoot";
import { JST_OFFSET, NOW } from "./boards";

export type Given = {
  readonly now?: number;
  readonly item?: Item | null;
  readonly scope?: Scope;
  readonly lastOkAt?: number | null;
  readonly load?: ReturnType<typeof initialState>["load"];
  readonly alerts?: AlertPermission;
  readonly view?: Route["view"];
  readonly pulls?: Pulls;
  readonly pullsLoad?: ReturnType<typeof initialState>["pullsLoad"];
  readonly detail?: OpenDetail;
  readonly shown?: Partial<
    Pick<
      ReturnType<typeof initialState>,
      "picked" | "ask" | "modesOpen" | "answering" | "steering" | "canceling" | "talk" | "language"
    >
  >;
  readonly onAsk?: () => void;
  readonly onReload?: () => void;
};

/** データを取り終えた状態から始まる偽の session。now と lastOkAt を差し替えると更新が止まった状態にできる */
export function readySession(board: Board | null, given: Given = {}): BoardSession {
  const opening = initialState(
    { scope: given.scope ?? { kind: "all" }, item: given.item ?? null, ...viewOf(given.view) },
    given.alerts ?? "unsupported",
  );
  return {
    opening: () => ({
      ...opening,
      ...given.shown,
      pulls: given.pulls ?? null,
      pullsLoad: given.pullsLoad ?? (given.pulls === undefined ? "loading" : "ok"),
      detail: given.detail ?? opening.detail,
      board,
      load: given.load ?? (board === null ? "badShape" : "ok"),
      lastOkAt: given.lastOkAt === undefined ? NOW : given.lastOkAt,
    }),
    start: () => () => undefined,
    chooseLanguage: () => undefined,
    askAlerts: () => given.onAsk?.(),
    go: () => undefined,
    read: () => undefined,
    readConflicts: () => undefined,
    send: () => undefined,
    change: () => undefined,
    add: () => undefined,
    keepDrafts: () => undefined,
    keepClosed: () => undefined,
    keepSteers: () => undefined,
    talk: () => undefined,
    stopTalk: () => undefined,
    keepTalks: () => undefined,
    reload: () => given.onReload?.(),
    now: () => given.now ?? NOW,
    offsetMinutes: () => JST_OFFSET,
  };
}

export function renderBoard(board: Board | null, given: Given = {}): ReturnType<typeof render> {
  return render(<BoardRoot session={readySession(board, given)} />);
}

export const lightsIn = (root: ParentNode): number => root.querySelectorAll("[data-light]").length;

const JAPANESE = /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}ー々]+/gu;

/** 画面に出た字（本文と、読み上げ・ヒントの属性）から日本語の連なりを全部取り出す */
export function japaneseRuns(root: Element): readonly string[] {
  const attrs = [...root.querySelectorAll("[aria-label],[title]")].flatMap((e) => [
    e.getAttribute("aria-label") ?? "",
    e.getAttribute("title") ?? "",
  ]);
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  const texts: string[] = [];
  for (let node = walker.nextNode(); node !== null; node = walker.nextNode()) {
    texts.push(node.nodeValue ?? "");
  }
  return [...texts, ...attrs].flatMap((text) => text.match(JAPANESE) ?? []);
}
