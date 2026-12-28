import { cleanup, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { LoopBoard } from "@/contract/loop-board.types";
import { loopOf, themeOf } from "../support/boards";
import { button, drawerIn, liveLoop, openUrl } from "../support/live-board";

afterEach(cleanup);

const board = loopOf("scene2");
const asking = themeOf(board, "asking");
const escalated = themeOf(board, "escalated");
const title = (): Element | null => drawerIn(document)?.querySelector(".lb-drawer-head h2") ?? null;
const onTitle = (): Promise<void> => waitFor(() => expect(document.activeElement).toBe(title()));
const later: LoopBoard = {
  ...board,
  themes: board.themes.map((t) =>
    t.lane === asking.lane ? { ...t, turns: t.turns.map((turn) => ({ ...turn, at: turn.at + 1 })) } : t,
  ),
};

describe("引き出しの焦点と名前", () => {
  it("開いている引き出しの名前は、テーマの題", async () => {
    liveLoop([board], asking.lane);
    await waitFor(() => expect(title()).not.toBeNull());
    expect(screen.getByRole("dialog", { name: title()?.textContent ?? "" })).toBeDefined();
    expect(screen.queryByRole("dialog", { name: "テーマのカンバン" })).toBeNull();
  });

  it("送った後と「次を開く」の後は、焦点を題へ移す", async () => {
    const run = liveLoop([board], asking.lane);
    await waitFor(() => expect(button("選んだ答えを送る")).toBeDefined());
    await run.user.click(button("選んだ答えを送る"));
    await onTitle();
    const next = screen.getByRole("link", { name: /次を開く/ });
    next.focus();
    run.urlHash.change(next.getAttribute("href") ?? "");
    await onTitle();
  });

  it("読み直しで別の問いになったら、焦点が外にあるときだけ題へ移す", async () => {
    const run = liveLoop([board], asking.lane);
    await waitFor(() => expect(button("選んだ答えを送る")).toBeDefined());
    const note = screen.getByRole("textbox", { name: /ひとこと/ });
    note.focus();
    run.poll(later);
    await waitFor(() => expect(run.answers.sent).toEqual([]));
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(document.activeElement).toBe(note);
    note.blur();
    run.poll(board);
    await onTitle();
  });

  it("エスカレーションへ移っても、題へ移す", async () => {
    const run = liveLoop([board], asking.lane);
    await waitFor(() => expect(title()).not.toBeNull());
    await waitFor(() => expect(button("閉じる")).toBeDefined());
    button("閉じる").blur();
    run.urlHash.change(openUrl(board, escalated.lane));
    await onTitle();
  });
});
