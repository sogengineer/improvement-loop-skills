import { cleanup, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { ChangeResult, Pulls } from "@/contract/loop-board.types";
import { appPullWith, boardWith, loopOf, loopWith, NOW, prWith, themeOf, themePullsWith } from "../support/boards";
import { fakeChangeSink } from "../support/fakes";
import { liveDone } from "../support/live-board";

afterEach(cleanup);

const REPO = "example/ouchi-app";
const url = `https://github.com/${REPO}/pull/1`;
const base = loopOf("scene2");
const seed = themeOf(base, "awaiting_merge");
const theme = { ...seed, lane: "a", prs: [prWith({ number: 1, url })] };
const repo = { id: REPO, name: "ouchi-app" };
const board = boardWith(loopWith(base, { themes: [theme], past: [], repo, approve: "required" }));
const pulls: Pulls = {
  schema: 2,
  unknown: [],
  canMerge: true,
  merging: null,
  pulls: [appPullWith({ loop: base.key, lane: "a", number: 1, url })],
};

function open(sink = fakeChangeSink(), listed: Pulls = pulls) {
  const run = liveDone(board, null, { pulls: { kind: "ok", pulls: listed }, changes: sink });
  return { ...run, sink };
}

const opener = (): Promise<HTMLElement> => screen.findByRole("button", { name: "Approve の設定" });
const option = (name: string): HTMLElement => screen.getByRole("radio", { name });

describe("Approve の設定 の窓", () => {
  it("ブラウザ版では、開くボタンが無い", async () => {
    open(fakeChangeSink(), { ...pulls, canMerge: false });
    await waitFor(() => expect(document.querySelector(".lb-done-row")).not.toBeNull());
    expect(screen.queryByRole("button", { name: "Approve の設定" })).toBeNull();
  });

  it("切り替えると送り、同じ値を押しても送らず、送る間はその行を押せず、失敗はその行に出す", async () => {
    let answer: (result: ChangeResult) => void = () => undefined;
    const reply = new Promise<ChangeResult>((resolve) => {
      answer = resolve;
    });
    const run = open(fakeChangeSink(reply));
    await run.user.click(await opener());
    const dialog = within(screen.getByRole("dialog", { name: "Approve の設定" }));
    expect(dialog.getByText(REPO)).toBeDefined();
    expect(dialog.getByText("Approve するまでマージできません")).toBeDefined();
    await run.user.click(option("必須"));
    expect(run.sink.sent).toEqual([]);
    await run.user.click(option("必須にしない"));
    expect(run.sink.sent).toEqual([{ kind: "mode", repo: REPO, approve: "optional" }]);
    expect(option("必須にしない").getAttribute("aria-disabled")).toBe("true");
    await run.user.click(option("必須にしない"));
    expect(run.sink.sent.length).toBe(1);
    answer("failed");
    await waitFor(() => expect(dialog.getByRole("alert").textContent).toContain("できませんでした"));
    expect(dialog.getByRole("alert").closest("li")?.textContent).toContain(REPO);
    await run.user.click(dialog.getByRole("button", { name: "閉じる" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await run.user.click(await opener());
    expect(screen.queryByRole("alert")).toBeNull();
  });
});

describe("事実の表の Approve", () => {
  const cases = [
    [{ needed: true, state: "none", at: null }, "まだ（必須）"],
    [{ needed: false, state: "none", at: null }, "まだ（必須ではありません）"],
    [{ needed: false, state: "changed", at: NOW }, "中身が変わったので、外れました"],
    [{ needed: true, state: "approved", at: NOW }, "今日"],
  ] as const;
  const approveRow = (): string | null =>
    [...document.querySelectorAll(".lb-pull-facts > div")]
      .find((row) => row.querySelector("dt")?.textContent === "Approve")
      ?.querySelector("dd")?.textContent ?? null;
  const detailed = (approve: unknown) =>
    themePullsWith({ repo: REPO, number: 1, url, draft: false, conflict: "none", approve, blocked: "" });

  for (const [approve, text] of cases) {
    it(`${approve.state}（必須 ${String(approve.needed)}）: ${text}`, async () => {
      liveDone(
        board,
        { loop: base.key, lane: "a" },
        {
          pulls: { kind: "ok", pulls },
          themePulls: { kind: "ok", pulls: detailed(approve) },
        },
      );
      await waitFor(() => expect(approveRow()).toContain(text));
    });
  }

  it("ブラウザ版では、行を出さない", async () => {
    liveDone(
      board,
      { loop: base.key, lane: "a" },
      {
        pulls: { kind: "ok", pulls: { ...pulls, canMerge: false } },
        themePulls: { kind: "ok", pulls: detailed(null) },
      },
    );
    await waitFor(() => expect(document.querySelector(".lb-pull-facts")?.textContent).toContain("検査"));
    expect(approveRow()).toBeNull();
  });
});
