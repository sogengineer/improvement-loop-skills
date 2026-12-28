import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { LoopBoard } from "@/contract/loop-board.types";
import { OFFLINE_AFTER_MS } from "@/domain/poll-delay";
import { boardWith, loopOf, NOW, runnerWith, themeOf } from "../support/boards";
import { button, drawerIn, liveLoop, openUrl } from "../support/live-board";
import { renderBoard } from "../support/render-board";

afterEach(cleanup);

const board = loopOf("scene2");
const asking = themeOf(board, "asking");
const escalated = themeOf(board, "escalated");
const open = (lane: string): string => openUrl(board, lane);
const radios = (): HTMLInputElement[] => screen.getAllByRole<HTMLInputElement>("radio");
const sendButton = (): HTMLElement => button("選んだ答えを送る");
const confirmOpen = (): boolean =>
  document.querySelector(".lb-drawer dialog[role='alertdialog']")?.hasAttribute("open") === true;

describe("出してはいけない物", () => {
  it("更新が止まったら、ランナーの合図を今のことのように出さない", () => {
    const running = boardWith(loopOf("scene1"));
    const scope = { kind: "loop", key: loopOf("scene1").key } as const;
    renderBoard(running, { scope });
    expect(document.querySelector(".lb-head")?.textContent).toContain("合図");
    cleanup();
    renderBoard(running, { scope, now: NOW + OFFLINE_AFTER_MS + 1, lastOkAt: NOW });
    expect(document.querySelector(".lb-head")?.textContent).not.toContain("合図");
  });

  it("止められないループには「ループを止める」を出さない", async () => {
    liveLoop([runnerWith(board, { canHalt: false })]);
    await waitFor(() => expect(screen.getByRole("heading", { level: 1 })).toBeDefined());
    expect(screen.queryByRole("button", { name: "ループを止める" })).toBeNull();
  });

  it("合言葉の無い画面は、送る・もう一度・やめる・止める・再開を出さない", async () => {
    const forbidden = /選んだ答えを送る|もう一度試す|やめる|ループを止める|ループを再開する/;
    for (const [on, lane] of [
      [board, asking.lane],
      [board, escalated.lane],
      [loopOf("scene4"), null],
      [loopOf("scene1"), null],
    ] as const) {
      liveLoop([on], lane, "recorded", false);
      await waitFor(() => expect(screen.getByRole("heading", { level: 1 })).toBeDefined());
      await waitFor(() => expect(drawerIn(document) === null).toBe(lane === null));
      expect(screen.queryByRole("button", { name: forbidden })).toBeNull();
      cleanup();
    }
  });
});

describe("確認の窓", () => {
  const ask = async (run: ReturnType<typeof liveLoop>): Promise<void> => {
    await waitFor(() => expect(radios()).toHaveLength(2));
    await run.user.click(button("このテーマをやめる"));
    await waitFor(() => expect(confirmOpen()).toBe(true));
  };

  it("対応待ちが替わったら閉じる", async () => {
    const run = liveLoop([board], asking.lane);
    await ask(run);
    run.poll({
      ...board,
      themes: board.themes.map((t) => ({ ...t, turns: t.turns.map((turn) => ({ ...turn, at: turn.at + 1 })) })),
    });
    await waitFor(() => expect(confirmOpen()).toBe(false));
  });

  it("引き出しを移って戻ったら閉じている", async () => {
    const run = liveLoop([board], asking.lane);
    await ask(run);
    run.urlHash.change(open(escalated.lane));
    await waitFor(() => expect(button("もう一度試す")).toBeDefined());
    run.urlHash.change(open(asking.lane));
    await waitFor(() => expect(radios()).toHaveLength(2));
    expect(confirmOpen()).toBe(false);
  });
});

describe("送る中身の守り", () => {
  it("案に無い値を選んだままでは送らない", async () => {
    const off: LoopBoard = {
      ...board,
      themes: board.themes.map((t) => ({
        ...t,
        turns: t.turns.map((turn) =>
          turn.kind === "question" ? { ...turn, question: { ...turn.question, recommended: "none" } } : turn,
        ),
      })),
    };
    const run = liveLoop([off], asking.lane);
    await waitFor(() => expect(radios()).toHaveLength(2));
    expect(sendButton().matches("[disabled], [aria-disabled='true']")).toBe(true);
    fireEvent.click(sendButton());
    expect(run.answers.sent).toEqual([]);
  });

  it("ひとことは2000字まで", async () => {
    liveLoop([board], asking.lane);
    await waitFor(() => expect(radios()).toHaveLength(2));
    const note = within(document.body).getByRole("textbox", { name: /ひとこと/ });
    expect(note.getAttribute("maxlength")).toBe("2000");
  });
});

describe("引き出しを移ったら忘れる", () => {
  const sentLine = (): string => document.querySelector(".lb-drawer .lb-q[role='status']")?.textContent ?? "";
  const notice = (): string => document.querySelector(".lb-drawer [role='alert']")?.textContent ?? "";
  const closed: LoopBoard = {
    ...board,
    themes: board.themes.map((t) => (t.lane === asking.lane ? { ...t, turns: [] } : t)),
  };

  it("「記録していません」の知らせは、戻ったときには出さない", async () => {
    const run = liveLoop([board, closed], asking.lane, "gone");
    await waitFor(() => expect(radios()).toHaveLength(2));
    await run.user.click(sendButton());
    await waitFor(() => expect(notice()).toContain("記録していません"));
    run.urlHash.change(open(escalated.lane));
    await waitFor(() => expect(button("もう一度試す")).toBeDefined());
    run.urlHash.change(open(asking.lane));
    await waitFor(() => expect(document.querySelector(".lb-drawer-head h2")?.textContent).toContain("リファクタ"));
    expect(document.querySelector(".lb-drawer")?.textContent).not.toContain("記録していません");
  });

  it("送った結果は、送った引き出しにだけ出し、記録が追いついた後に戻ると出さない", async () => {
    const run = liveLoop([board], asking.lane);
    await waitFor(() => expect(radios()).toHaveLength(2));
    await run.user.click(sendButton());
    await waitFor(() => expect(sentLine()).toContain("受け付けました"));
    const other = themeOf(board, "awaiting_merge");
    run.urlHash.change(open(other.lane));
    await waitFor(() => expect(document.querySelector(".lb-end a")).not.toBeNull());
    expect(sentLine()).toBe("");
    run.poll({
      ...closed,
      themes: closed.themes.map((t) => (t.lane === asking.lane ? { ...t, state: "running" } : t)),
    });
    await new Promise((resolve) => setTimeout(resolve, 20));
    run.urlHash.change(open(escalated.lane));
    run.urlHash.change(open(asking.lane));
    await waitFor(() => expect(document.querySelector(".lb-drawer-head h2")?.textContent).toContain("リファクタ"));
    expect(sentLine()).toBe("");
  });
});
