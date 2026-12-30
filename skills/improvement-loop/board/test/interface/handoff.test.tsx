import { cleanup, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { LoopBoard, ThemeDetail } from "@/contract/loop-board.types";
import type { DetailFetch } from "@/domain/poll-plan";
import labelsSource from "@/interface/copy/ui-labels.ts?raw";
import { detailOf, loopOf, loopWith, rawDetail, themeOf } from "../support/boards";
import { button, choiceRadios, drawerIn, figureIn, liveLoop, openUrl, stopNamesIn } from "../support/live-board";
import { japaneseRuns } from "../support/render-board";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const board = loopOf("scene2");
const asking = themeOf(board, "asking");
const running = themeOf(board, "running");
const asked = detailOf("asking");
const returned = detailOf("returned");
const REVIEW = 3;

type Run = ReturnType<typeof liveLoop>;

const open = (lane: string, detail: DetailFetch, loop: LoopBoard = board): Run =>
  liveLoop([loop], lane, "recorded", true, undefined, () => detail);
const ok = (detail: ThemeDetail): DetailFetch => ({ kind: "ok", detail });
/** 受け渡しの見出し。カンバンの列も同じ名前なので、引き出しの中だけを探す。窓が開くまで待たないと、開いた時に焦点が題へ移る */
const heading = (name: string): Promise<HTMLElement> =>
  waitFor(() => {
    const found = drawerIn(document)?.querySelector<HTMLElement>(".lb-handoff h2");
    if (found?.textContent !== name) {
      throw new Error(`受け渡しの見出しが「${name}」でない`);
    }
    return found;
  });
const go = (run: Run, at: number, lane = running.lane): void => {
  run.urlHash.change(openUrl(board, lane, at));
};
/** リンクを押した形。偽の URL の口は href を追わないので、焦点を当てて同じ行き先へ移す */
const follow = (run: Run, link: HTMLElement): void => {
  link.focus();
  run.urlHash.change(link.getAttribute("href") ?? "");
};
const boxOf = (name: string): HTMLElement => {
  const box = screen.getByRole("heading", { level: 3, name }).closest("section");
  if (box === null) {
    throw new Error(`${name} の箱が無い`);
  }
  return box;
};
/** 見本の受け渡しを1つだけ差し替える */
const patched = (at: number, change: Readonly<Record<string, unknown>>): ThemeDetail => {
  const { handoffs } = rawDetail("returned");
  if (!Array.isArray(handoffs)) {
    throw new Error("見本に受け渡しが無い");
  }
  const next = handoffs.map((value: unknown, i) =>
    i === at && typeof value === "object" && value !== null ? { ...value, ...change } : value,
  );
  return detailOf("returned", { handoffs: next });
};
const group = (items: readonly string[], more = 0) => ({
  kind: "minor",
  from: null,
  items,
  count: items.length,
  more,
});

describe("たどった道の駅", () => {
  it("済みの駅はリンクで、回と戻した理由を名前に持ち、選んだ駅だけ aria-current が付く", async () => {
    const run = open(running.lane, ok(returned));
    await heading("PR の公開");
    const names = stopNamesIn(run.container);
    expect(names).toHaveLength(11);
    expect(names[3]).toContain("戻した理由: 検査に落ちた");
    expect(names[6]).toContain("戻した理由: 重大な指摘 1件");
    expect(names.filter((name) => name.includes("戻した理由"))).toHaveLength(2);
    const figure = figureIn(run.container);
    expect(figure?.getAttribute("aria-label")).toBe("たどった道");
    expect(figure?.closest("[role='img']")).toBeNull();
    const current = [...(figure?.querySelectorAll("[aria-current='step']") ?? [])];
    expect(current.map((e) => e.getAttribute("aria-label"))).toEqual([names[10]]);
  });

  it("これから通る駅は押せず、「これから」と読む", async () => {
    const run = open(asking.lane, ok(asked));
    await heading("レビュー");
    expect(stopNamesIn(run.container)).toHaveLength(4);
    const ahead = figureIn(run.container)?.querySelectorAll(".lb-station[data-state='ahead']") ?? [];
    expect([...ahead].map((e) => [e.querySelector("a"), e.textContent?.includes("これから")])).toEqual([
      [null, true],
      [null, true],
    ]);
  });
});

describe("受け渡しの箱", () => {
  it("組の見出し・相手・結果のバッジを出し、相手から前後の駅へ移れる", async () => {
    const run = open(running.lane, ok(returned));
    await heading("PR の公開");
    go(run, 5);
    await heading("レビュー 2回目");
    const received = within(boxOf("受け取ったもの"));
    expect(received.getAllByRole("heading", { level: 4 }).map((h) => h.textContent)).toEqual([
      "ここまでの変更",
      "受け入れの条件",
      "検査",
      "メモ",
    ]);
    const sent = within(boxOf("渡したもの"));
    expect(sent.getByText("戻す")).toBeDefined();
    expect(sent.getByRole("heading", { level: 4 }).textContent).toBe("重大な指摘（高）");
    follow(run, sent.getByRole("link", { name: "実装 3回目 へ" }));
    await heading("実装 3回目");
    follow(run, within(boxOf("受け取ったもの")).getByRole("link", { name: "レビュー 2回目 から" }));
    await heading("レビュー 2回目");
  });

  it("6件目からは畳み、押すと出る。配る側が切った行の数は、いつも出す", async () => {
    const items = ["a1", "a2", "a3", "a4", "a5", "a6", "a7"];
    const run = open(running.lane, ok(patched(5, { sent: [group(items, 14)] })));
    await heading("PR の公開");
    go(run, 5);
    await heading("レビュー 2回目");
    const fold = await screen.findByRole("button", { name: "ほか2件を見る" });
    expect(fold.getAttribute("aria-expanded")).toBe("false");
    expect(within(boxOf("渡したもの")).getByText("ほか14行")).toBeDefined();
    await run.user.click(fold);
    expect(fold.getAttribute("aria-expanded")).toBe("true");
    expect(screen.getByText("a7")).toBeDefined();
  });

  it("5件までは畳まず、何も無い箱はそう書く", async () => {
    const items = ["a1", "a2", "a3", "a4", "a5"];
    const run = open(running.lane, ok(patched(5, { sent: [group(items)], received: [] })));
    await heading("PR の公開");
    go(run, 5);
    await heading("レビュー 2回目");
    expect(screen.getByText("a5")).toBeDefined();
    expect(screen.queryByRole("button", { name: /を見る/ })).toBeNull();
    expect(within(boxOf("受け取ったもの")).getByText("受け取ったものはありません。")).toBeDefined();
  });

  it("進めているステップは、渡したものが終わると出ると書く", async () => {
    const now = patched(8, { sent: [], end: null });
    const path = now.path.slice(0, 9).map((v, i) => (i === 8 ? { ...v, state: "here" as const, minutes: null } : v));
    open(running.lane, ok({ ...now, path, handoffs: now.handoffs.slice(0, 9) }));
    await heading("レビュー 3回目");
    expect(within(boxOf("渡したもの")).getByText("終わると、ここに出ます。")).toBeDefined();
    expect(within(boxOf("したこと")).getByText("変更を読んでいます。")).toBeDefined();
  });

  it("どの駅の日本語も、言葉の表かデータの字の中にある", async () => {
    const run = open(running.lane, ok(returned));
    await heading("PR の公開");
    const values = JSON.stringify([rawDetail("returned"), board]);
    for (const at of returned.path.keys()) {
      go(run, at);
      await waitFor(() =>
        expect(figureIn(run.container)?.querySelectorAll("a")[at]?.getAttribute("aria-current")).toBe("step"),
      );
      const drawer = drawerIn(run.container);
      for (const word of drawer === null ? [] : japaneseRuns(drawer)) {
        expect(labelsSource.includes(word) || values.includes(word), `「${word}」`).toBe(true);
      }
    }
  });
});

describe("駅の移り", () => {
  it("駅を押すと受け渡しが替わり、焦点は押した駅に残る", async () => {
    const run = open(running.lane, ok(returned));
    await heading("PR の公開");
    const [stop] = figureIn(run.container)?.querySelectorAll("a") ?? [];
    expect(stop).toBeDefined();
    if (stop !== undefined) {
      follow(run, stop);
    }
    await heading("設計");
    expect(document.activeElement?.getAttribute("aria-label")).toBe(stopNamesIn(run.container)[0]);
  });

  it("「前のステップ」は端で押せなくなり、焦点は受け渡しの見出しへ移る", async () => {
    const run = open(running.lane, ok(returned));
    await heading("PR の公開");
    expect(screen.queryByRole("link", { name: "次のステップ" })).toBeNull();
    go(run, 1);
    await heading("実装 1回目");
    follow(run, await screen.findByRole("link", { name: "前のステップ" }));
    const design = await heading("設計");
    await waitFor(() => expect(document.activeElement).toBe(design));
    expect(screen.queryByRole("link", { name: "前のステップ" })).toBeNull();
  });

  it("駅が替わったときだけ、2列なら右の列を先頭へ、1列なら受け渡しが見える所へ送る", async () => {
    const boxes = vi.spyOn(Element.prototype, "getClientRects");
    const into = vi.spyOn(Element.prototype, "scrollIntoView").mockImplementation(() => undefined);
    const one = new DOMRect(0, 0, 1, 1);
    const run = open(running.lane, ok(returned));
    await heading("PR の公開");
    expect(into).not.toHaveBeenCalled();
    boxes.mockReturnValue(Object.assign([one], { item: () => one }));
    const side = run.container.querySelector(".lb-drawer-side");
    side?.scrollTo(0, 50);
    go(run, 1);
    await heading("実装 1回目");
    expect(side?.scrollTop).toBe(0);
    expect(into).not.toHaveBeenCalled();
    boxes.mockReturnValue(Object.assign([], { item: () => null }));
    go(run, 2);
    await heading("検査 1回目");
    expect(into).toHaveBeenCalledWith({ block: "nearest" });
  });
});

describe("答えながら別の駅を見る", () => {
  it("別の駅を見ている間は送るボタンが無く、戻ると選んだ案と「ひとこと」が残っている", async () => {
    const run = open(asking.lane, ok(asked));
    await waitFor(() => expect(choiceRadios()).toHaveLength(2));
    await run.user.click(choiceRadios()[1] ?? document.body);
    await run.user.type(screen.getByRole("textbox", { name: /ひとこと/ }), "残す");
    go(run, 1, asking.lane);
    await heading("実装");
    expect(screen.queryByRole("button", { name: "選んだ答えを送る" })).toBeNull();
    expect(screen.queryByRole("textbox")).toBeNull();
    follow(run, screen.getByRole("link", { name: "対応待ちへ戻る" }));
    expect((await screen.findByRole<HTMLTextAreaElement>("textbox", { name: /ひとこと/ })).value).toBe("残す");
    expect(choiceRadios().map((r) => r.checked)).toEqual([false, true]);
    expect(button("選んだ答えを送る")).toBeDefined();
    const question = drawerIn(run.container)?.querySelector(".lb-q h2");
    await waitFor(() => expect(document.activeElement).toBe(question));
    go(run, REVIEW, asking.lane);
    expect(await screen.findByRole("textbox", { name: /ひとこと/ })).toBeDefined();
  });

  it("送った後に駅を移っても、受け付けたことは残る", async () => {
    const run = open(asking.lane, ok(asked));
    await run.user.click(await screen.findByRole("button", { name: "選んだ答えを送る" }));
    await screen.findByText(/受け付けました/);
    go(run, 0, asking.lane);
    await heading("設計");
    expect(screen.getByText(/受け付けました/)).toBeDefined();
  });

  it("中身を読めない間も、訳を書き、問いに答えて閉じられる", async () => {
    const run = open(asking.lane, { kind: "failed" });
    await run.user.click(await screen.findByRole("button", { name: "選んだ答えを送る" }));
    expect(run.answers.sent).toHaveLength(1);
    expect(figureIn(run.container)).toBeNull();
    expect(drawerIn(run.container)?.querySelector(".lb-route-sec [role='status']")?.textContent).not.toBe("");
    await run.user.click(button("閉じる"));
    await waitFor(() => expect(drawerIn(run.container)).toBeNull());
  });

  it("周の対応待ちには道が無いので、1列のまま", async () => {
    const round = loopWith(board, { roundTurns: asking.turns });
    const run = open("round", ok(asked), round);
    await screen.findByRole("button", { name: "選んだ答えを送る" });
    expect(drawerIn(run.container)?.getAttribute("data-columns")).toBe("false");
    expect(figureIn(run.container)).toBeNull();
  });
});
