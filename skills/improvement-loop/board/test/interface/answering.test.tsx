import { cleanup, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { Prefs } from "@/application/ports/prefs.port";
import type { LoopBoard, SendResult, Theme } from "@/contract/loop-board.types";
import { OFFLINE_AFTER_MS } from "@/domain/poll-delay";
import { boardWith, loopOf, NOW, runnerWith, themeOf } from "../support/boards";
import { fakePrefs } from "../support/fakes";
import { button, choiceRadios, drawerIn, liveLoop, openUrl } from "../support/live-board";
import { renderBoard } from "../support/render-board";

afterEach(cleanup);

const board = loopOf("scene2");
const theme = themeOf(board, "asking");
const note = (): HTMLTextAreaElement => screen.getByRole<HTMLTextAreaElement>("textbox", { name: /ひとこと/ });
const radios = choiceRadios;
const confirmIn = (root: ParentNode): HTMLElement => {
  const dialog = root.querySelector<HTMLElement>("dialog[role='alertdialog']");
  if (dialog === null) {
    throw new Error("確認の窓が無い");
  }
  return dialog;
};
const second = (): HTMLElement => {
  const found = radios().find((radio) => !radio.checked);
  if (found === undefined) {
    throw new Error("選んでいない案が無い");
  }
  return found;
};

/** 同じテーマの問いを別の番に差し替えた板 */
const replaced = (at: number): LoopBoard => ({
  ...board,
  themes: board.themes.map(
    (t): Theme => (t.lane === theme.lane ? { ...t, turns: t.turns.map((turn) => ({ ...turn, at })) } : t),
  ),
});

describe("問いに答える", () => {
  it("推す案が選ばれていて、送るまで何も送らない", async () => {
    const run = liveLoop([board], theme.lane);
    await waitFor(() => expect(radios()).toHaveLength(2));
    expect(radios().map((r) => r.checked)).toEqual([true, false]);
    await run.user.click(second());
    await run.user.type(note(), "x");
    expect(run.answers.sent).toEqual([]);
    await run.user.click(button("選んだ答えを送る"));
    expect(run.answers.sent.map((s) => s.request)).toEqual([
      { kind: "answer", lane: theme.turns[0]?.lane, at: theme.turns[0]?.at, question: "q1", choice: "keep", text: "x" },
    ]);
  });

  it("閉じて開き直しても、送れなくても、選んだ案と字は残る", async () => {
    const run = liveLoop([board], theme.lane, "failed");
    await waitFor(() => expect(radios()).toHaveLength(2));
    await run.user.click(second());
    await run.user.type(note(), "残す");
    await run.user.click(button("選んだ答えを送る"));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toContain("送れませんでした"));
    await run.user.click(button("閉じる"));
    await waitFor(() => expect(drawerIn(run.container)).toBeNull());
    run.urlHash.change(openUrl(board, theme.lane));
    await waitFor(() => expect(radios()[1]?.checked).toBe(true));
    expect(note().value).toBe("残す");
  });

  it("送っている間は、同じ番の「送る」も「やめる」も押せず、二重に送らない", async () => {
    const run = liveLoop([board], theme.lane, new Promise<SendResult>(() => undefined));
    await waitFor(() => expect(radios()).toHaveLength(2));
    await run.user.click(button("選んだ答えを送る"));
    await waitFor(() => expect(drawerIn(run.container)?.textContent).toContain("送っています"));
    const locked = [button(/選んだ答えを送る/), button(/このテーマをやめる/)];
    for (const each of locked) {
      expect(each.matches("[disabled], [aria-disabled='true'], [aria-busy='true']")).toBe(true);
      await run.user.click(each);
    }
    expect(run.answers.sent).toHaveLength(1);
  });

  it("受け付けられたら、記録が追いつくまで「受け付けました」を出し、「答えを選ぶ」に戻さない", async () => {
    const run = liveLoop([board], theme.lane);
    await waitFor(() => expect(radios()).toHaveLength(2));
    await run.user.click(button("選んだ答えを送る"));
    await waitFor(() =>
      expect(document.querySelector(".lb-drawer .lb-q[role='status']")?.textContent).toContain("受け付けました"),
    );
    const card = run.container.querySelector(`.lb-card a[href$="${encodeURIComponent(theme.lane)}"]`);
    expect(card?.closest(".lb-card")?.textContent).not.toContain("答えを選ぶ");
    expect(screen.getByRole("link", { name: /次を開く（残り2件）/ })).toBeDefined();
  });

  it("番が終わっていたら、読み直して知らせ、選んだ案を次の問いへ持ち越さない", async () => {
    const run = liveLoop([board, replaced(1)], theme.lane, "gone");
    await waitFor(() => expect(radios()).toHaveLength(2));
    await run.user.click(second());
    await run.user.click(button("選んだ答えを送る"));
    await waitFor(() => expect(radios()[0]?.checked).toBe(true));
    expect(radios()[1]?.checked).toBe(false);
  });

  it("番が終わって次の問いが無ければ、そう知らせる", async () => {
    const run = liveLoop(
      [board, { ...board, themes: board.themes.map((t) => (t.lane === theme.lane ? { ...t, turns: [] } : t)) }],
      theme.lane,
      "gone",
    );
    await waitFor(() => expect(radios()).toHaveLength(2));
    await run.user.click(button("選んだ答えを送る"));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toContain("送った答えは記録していません"));
    expect(drawerIn(run.container)?.textContent).not.toContain("もう対応待ちは終わっています");
    expect(screen.getByRole("link", { name: /次を開く/ })).toBeDefined();
  });

  it("中身を読めない問いは、送るボタンを出さず「読み込み直す」だけ", async () => {
    const unreadable: LoopBoard = {
      ...board,
      themes: board.themes.map((t) => ({
        ...t,
        turns: t.turns.map((turn) =>
          turn.kind === "question" ? { ...turn, question: { ...turn.question, choices: [] } } : turn,
        ),
      })),
    };
    const run = liveLoop([unreadable], theme.lane);
    await waitFor(() => expect(drawerIn(run.container)).not.toBeNull());
    const drawer = within(run.container);
    expect(drawer.getByRole("button", { name: "読み込み直す" })).toBeDefined();
    expect(drawer.queryByRole("button", { name: /送る|やめる/ })).toBeNull();
  });

  it("エスカレーションは「もう一度試す」で指示を送る", async () => {
    const escalated = themeOf(board, "escalated");
    const run = liveLoop([board], escalated.lane);
    await waitFor(() => expect(button("もう一度試す")).toBeDefined());
    await run.user.click(button("もう一度試す"));
    expect(run.answers.sent[0]?.request).toEqual({
      kind: "instruct",
      instruction: "retry",
      lane: escalated.turns[0]?.lane,
      at: escalated.turns[0]?.at,
    });
  });

  it("「ループを止める」は指示を、「ループを再開する」は起こし直しを送る", async () => {
    const running = liveLoop([board]);
    await waitFor(() => expect(button("ループを止める")).toBeDefined());
    await running.user.click(button("ループを止める"));
    await running.user.click(within(confirmIn(running.container)).getByRole("button", { name: "ループを止める" }));
    expect(running.answers.sent[0]?.request).toStrictEqual({ kind: "instruct", instruction: "halt", lane: "" });
    cleanup();
    const down = liveLoop([loopOf("scene4")]);
    await waitFor(() => expect(button("ループを再開する")).toBeDefined());
    await down.user.click(button("ループを再開する"));
    expect(down.answers.sent[0]?.request).toEqual({ kind: "restart" });
  });

  it("使用量の上限の間は、再開のボタンを出さない", async () => {
    liveLoop([{ ...loopOf("scene3"), deferred: [] }]);
    await waitFor(() => expect(screen.getByRole("heading", { level: 1 })).toBeDefined());
    expect(screen.queryByRole("button", { name: /再開/ })).toBeNull();
  });
});

describe("記録されなかった操作", () => {
  const lostAnswer = "送った答えは記録していません。前の問いは、もう終わっていました";
  const lostInstruct = "送った指示は記録していません。前の対応待ちは、もう終わっていました";
  const next = replaced((theme.turns[0]?.at ?? 0) + 1);
  const escalated = themeOf(board, "escalated");
  const notice = (): string | null => document.querySelector(".lb-drawer [role='alert']")?.textContent ?? null;

  it("答えが断られ、同じレーンに次の問いが来ていても知らせ、ほかの引き出しには出ない", async () => {
    const run = liveLoop([board, next], theme.lane, "gone");
    await waitFor(() => expect(radios()).toHaveLength(2));
    await run.user.click(button("選んだ答えを送る"));
    await waitFor(() => expect(notice()).toBe(lostAnswer));
    expect(radios()).toHaveLength(2);
    run.urlHash.change(openUrl(board, escalated.lane));
    await waitFor(() => expect(button("もう一度試す")).toBeDefined());
    expect(notice()).toBeNull();
    run.urlHash.change(openUrl(board, theme.lane));
    await waitFor(() => expect(radios()).toHaveLength(2));
    expect(notice()).toBeNull();
  });

  it("次の問いが無くても知らせ、引き出しを閉じると消える", async () => {
    const gone = { ...board, themes: board.themes.map((t) => (t.lane === theme.lane ? { ...t, turns: [] } : t)) };
    const run = liveLoop([board, gone], theme.lane, "gone");
    await waitFor(() => expect(radios()).toHaveLength(2));
    await run.user.click(button("選んだ答えを送る"));
    await waitFor(() => expect(notice()).toBe(lostAnswer));
    await run.user.click(button("閉じる"));
    await waitFor(() => expect(drawerIn(run.container)).toBeNull());
    run.urlHash.change(openUrl(board, theme.lane));
    await waitFor(() => expect(drawerIn(run.container)).not.toBeNull());
    expect(notice()).toBeNull();
  });

  it("次に何か送ると消える", async () => {
    const run = liveLoop([board, next], theme.lane, "gone");
    await waitFor(() => expect(radios()).toHaveLength(2));
    await run.user.click(button("選んだ答えを送る"));
    await waitFor(() => expect(notice()).toBe(lostAnswer));
    run.answers.reply("recorded");
    await run.user.click(button("選んだ答えを送る"));
    await waitFor(() => expect(notice()).toBeNull());
  });

  it("「もう一度試す」と「やめる」が断られたら、指示の言葉で知らせる", async () => {
    const run = liveLoop([board], escalated.lane, "gone");
    await waitFor(() => expect(button("もう一度試す")).toBeDefined());
    await run.user.click(button("もう一度試す"));
    await waitFor(() => expect(notice()).toBe(lostInstruct));
    cleanup();
    const quit = liveLoop([board], theme.lane, "gone");
    await waitFor(() => expect(radios()).toHaveLength(2));
    await quit.user.click(button("このテーマをやめる"));
    const dialog = quit.container.querySelector<HTMLElement>(".lb-drawer dialog[role='alertdialog']");
    await quit.user.click(within(dialog ?? quit.container).getByRole("button", { name: "このテーマをやめる" }));
    await waitFor(() => expect(notice()).toBe(lostInstruct));
  });
});

describe("再開と停止の失敗の知らせ", () => {
  const down = loopOf("scene4");
  const live = loopOf("scene1");
  const failures = (): number => screen.queryAllByText(/ランナーを起こせませんでした|送れませんでした/).length;

  it("その操作を出せなくなったら忘れ、また出せるようになっても出さない", async () => {
    for (const [name, before, between, result] of [
      ["ループを再開する", down, live, "not_started"],
      ["ループを止める", live, down, "failed"],
    ] as const) {
      const run = liveLoop([before], null, result);
      await waitFor(() => expect(button(name)).toBeDefined());
      await run.user.click(button(name));
      if (name === "ループを止める") {
        await run.user.click(within(confirmIn(run.container)).getByRole("button", { name }));
      }
      await waitFor(() => expect(failures()).toBe(1));
      run.poll(between);
      await waitFor(() => expect(screen.queryByRole("button", { name })).toBeNull());
      run.poll(before);
      await waitFor(() => expect(button(name)).toBeDefined());
      expect(failures()).toBe(0);
      cleanup();
    }
  });
});

describe("画面を読み込み直してと出すとき", () => {
  it("書いた字があっても、読み込み直すことだけを伝える（下書きは残る）", async () => {
    const run = liveLoop([board], theme.lane, "refused");
    await waitFor(() => expect(radios()).toHaveLength(2));
    await run.user.type(note(), "長い字");
    await run.user.click(button("選んだ答えを送る"));
    await waitFor(() => expect(screen.getByText("送れませんでした。画面を読み込み直してください")).toBeDefined());
  });

  it("つながらなかったときは、起こし直して読み込み直すように伝える（起こし直すと合言葉が変わる）", async () => {
    const run = liveLoop([board], theme.lane, "unreachable");
    await waitFor(() => expect(radios()).toHaveLength(2));
    await run.user.click(button("選んだ答えを送る"));
    await waitFor(() =>
      expect(screen.getByRole("alert").textContent).toContain(
        "Loop Board につながりません。起こし直して、画面を読み込み直してから送ってください",
      ),
    );
  });

  it("終わった対応待ちに送り、読み直しても替わらないときは、読み直したとは言わない", async () => {
    const run = liveLoop([board], theme.lane, "gone");
    await waitFor(() => expect(radios()).toHaveLength(2));
    await run.user.click(button("選んだ答えを送る"));
    await waitFor(() => expect(screen.getByText("もう対応待ちは終わっています")).toBeDefined());
    expect(drawerIn(run.container)?.textContent).not.toContain("読み込み直しました");
  });
});

describe("ループを止める前の確かめ", () => {
  const running = loopOf("scene1");
  const withRunner = (runner: Partial<LoopBoard["runner"]>): LoopBoard => runnerWith(running, runner);
  const isOpen = (root: ParentNode): boolean => confirmIn(root).hasAttribute("open");
  const ask = async (on: LoopBoard) => {
    const run = liveLoop([on]);
    await waitFor(() => expect(button("ループを止める")).toBeDefined());
    await run.user.click(button("ループを止める"));
    await waitFor(() => expect(isOpen(run.container)).toBe(true));
    return run;
  };

  it("動いている作業があれば、打ち切られる件数とやり直しを伝え、戻る側に焦点を置く", async () => {
    const run = await ask(withRunner({ running: 2 }));
    const dialog = confirmIn(run.container);
    expect(dialog.textContent).toContain("ループを止めますか");
    expect(dialog.textContent).toContain(
      "いま動いている作業 2件は、途中で打ち切られます。再開すると、そのステップを最初からやり直します",
    );
    expect(dialog.contains(document.activeElement)).toBe(true);
    expect(document.activeElement?.textContent).toBe("止めずに戻る");
    expect(run.answers.sent).toEqual([]);
    await run.user.click(within(dialog).getByRole("button", { name: "止めずに戻る" }));
    await waitFor(() => expect(isOpen(run.container)).toBe(false));
    expect(run.answers.sent).toEqual([]);
  });

  it("動いている作業が無ければ、続きから進むと伝える。Esc は窓だけを閉じて送らない", async () => {
    const run = await ask(withRunner({ running: 0 }));
    expect(confirmIn(run.container).textContent).toContain("再開すると、続きから進みます");
    expect(confirmIn(run.container).textContent).not.toContain("打ち切られます");
    await run.user.keyboard("{Escape}");
    await waitFor(() => expect(isOpen(run.container)).toBe(false));
    expect(run.answers.sent).toEqual([]);
  });

  it("止められなくなったら窓を閉じ、また止められるようになっても勝手に開かない", async () => {
    const on = withRunner({ running: 2 });
    const run = await ask(on);
    run.poll(withRunner({ canHalt: false }));
    await waitFor(() => expect(screen.queryByRole("button", { name: "ループを止める" })).toBeNull());
    run.poll(on);
    await waitFor(() => expect(button("ループを止める")).toBeDefined());
    expect(run.container.querySelector("dialog[role='alertdialog'][open]")).toBeNull();
  });
});

describe("書きかけの答えは、読み込み直しても残る", () => {
  const open = (on: LoopBoard, prefs: Prefs, reply: SendResult = "refused") =>
    liveLoop([on], theme.lane, reply, true, prefs);

  it("選んだ案と字が戻り、時刻の違う次の問いには戻らない", async () => {
    const prefs = fakePrefs();
    const run = open(board, prefs);
    await waitFor(() => expect(radios()).toHaveLength(2));
    await run.user.click(second());
    await run.user.type(note(), "残す字");
    cleanup();
    open(board, prefs);
    await waitFor(() => expect(radios()[1]?.checked).toBe(true));
    expect(note().value).toBe("残す字");
    cleanup();
    open(replaced(1), prefs);
    await waitFor(() => expect(radios()).toHaveLength(2));
    expect(radios()[0]?.checked).toBe(true);
    expect(note().value).toBe("");
    expect(prefs.readDrafts()).toEqual({});
  });

  it("記録できたら消す", async () => {
    const prefs = fakePrefs();
    const run = open(board, prefs, "recorded");
    await waitFor(() => expect(radios()).toHaveLength(2));
    await run.user.type(note(), "字");
    expect(Object.keys(prefs.readDrafts())).toHaveLength(1);
    await run.user.click(button("選んだ答えを送る"));
    await waitFor(() => expect(prefs.readDrafts()).toEqual({}));
  });
});

describe("更新が止まったことを、引き出しの中でも見せる", () => {
  const stale = "更新が止まっています";
  const inDrawer = (): string =>
    document.querySelector(".lb-drawer [role='status'].lb-drawer-stale")?.textContent ?? "";

  it("止まっている間だけ、引き出しの題の下に出す", () => {
    renderBoard(boardWith(board), { item: { loop: board.key, lane: theme.lane } });
    expect(inDrawer()).toBe("");
    cleanup();
    renderBoard(boardWith(board), {
      item: { loop: board.key, lane: theme.lane },
      now: NOW + OFFLINE_AFTER_MS + 1,
      lastOkAt: NOW,
    });
    expect(inDrawer()).toContain(stale);
  });
});
