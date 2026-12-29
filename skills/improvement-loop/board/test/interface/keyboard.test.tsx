import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { boardOf, loopOf, themeOf } from "../support/boards";
import { choiceRadios, drawerIn, liveLoop } from "../support/live-board";
import { renderBoard } from "../support/render-board";

afterEach(cleanup);

describe("キーボードだけで操作する（AC2）", () => {
  it("通知のボタンに Tab で届き、Enter で許可を求める", async () => {
    let asked = 0;
    renderBoard(boardOf("scene1"), { alerts: "default", onAsk: () => (asked += 1) });
    const user = userEvent.setup();
    screen.getByRole("heading", { level: 1 }).focus();
    await user.tab();
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "通知を受け取る" }));
    await user.keyboard("{Enter}");
    expect(asked).toBe(1);
  });

  it("画面の切り替えの次に、カードの題に Tab で届き、行き先はそのテーマの URL", async () => {
    renderBoard(boardOf("scene1"));
    const user = userEvent.setup();
    screen.getByRole("heading", { level: 1 }).focus();
    for (const name of [/^進捗/, /^マージと完了/]) {
      await user.tab();
      expect(document.activeElement).toBe(screen.getByRole("link", { name }));
    }
    await user.tab();
    const link = document.activeElement;
    expect(link?.closest(".lb-card")).not.toBeNull();
    expect(link?.getAttribute("href")).toMatch(/^#item=.+&in=/);
  });

  it("カードを開き、案を選んで送り、閉じるまで、キーボードだけでできる", async () => {
    const board = loopOf("scene2");
    const theme = themeOf(board, "asking");
    const run = liveLoop([board]);
    await waitFor(() => expect(run.container.querySelector(".lb-card")).not.toBeNull());
    const card = run.container.querySelector<HTMLAnchorElement>(
      `.lb-card a[href$="${encodeURIComponent(theme.lane)}"]`,
    );
    card?.focus();
    await run.user.keyboard("{Enter}");
    run.urlHash.change(card?.getAttribute("href") ?? "");
    await waitFor(() => expect(drawerIn(run.container)).not.toBeNull());
    await waitFor(() => expect(choiceRadios()).toHaveLength(2));
    choiceRadios()[0]?.focus();
    await run.user.keyboard("{ArrowDown}");
    screen.getByRole("button", { name: "選んだ答えを送る" }).focus();
    await run.user.keyboard("{Enter}");
    expect(run.answers.sent[0]?.request).toMatchObject({ kind: "answer", choice: "keep" });
    await waitFor(() => expect(document.querySelector(".lb-drawer .lb-q[role='status']")).not.toBeNull());
    screen.getByRole("button", { name: "閉じる" }).focus();
    await run.user.keyboard("{Enter}");
    await waitFor(() => expect(drawerIn(run.container)).toBeNull());
  });
});
