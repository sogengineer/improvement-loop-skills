import { cleanup, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { SteerSink } from "@/application/ports/steer-sink.port";
import type { Board, LoopBoard, SteerResult, Theme } from "@/contract/loop-board.types";
import { formatRoute, type Item, ROUND_LANE } from "@/domain/route";
import type { Addition } from "@/domain/steering";
import { boardWith, loopWith, runningRound } from "../support/boards";
import { fakePrefs, fakeSteerSink, refusedDetail } from "../support/fakes";
import { button, drawerIn, liveSteer } from "../support/live-board";

afterEach(cleanup);

const only = (board: Board): LoopBoard => {
  const [loop] = board.loops;
  if (loop?.kind !== "read") {
    throw new Error("見本のループが読めない");
  }
  return loop;
};
const base = loopWith(only(runningRound()), { talks: false });
const board = boardWith(base);
const steered = ((): Theme => {
  const found = base.themes.find(({ steers }) => steers === 1);
  if (found === undefined) {
    throw new Error("追加の指定を持つ要求が見本に無い");
  }
  return found;
})();
const item: Item = { loop: base.key, lane: steered.lane };
const round: Item = { loop: base.key, lane: ROUND_LANE };
const ALL = { kind: "all" } as const;
const urlOf = (at: Item | null): string => formatRoute({ scope: ALL, view: "steer", item: at });
const TITLE = "オフラインの読み取りの間も利用者の「やめる」ですぐ止める";
const queuedTitle = "知らせの音の大きさを設定で選べるようにする";
const queuedName = base.queued[0]?.name ?? "";
const cancelOf: Addition = { kind: "cancel", loop: base.key, name: queuedName };

const FIELD = "欲しい変化";
const CONDITIONS = "受け入れの条件（1行に1つ・任意）";
const ACT = "この要求に追加する";
const TO_ROUND = "次の周へ送る";
const SWITCH = "宛先を次の周に替える";
const field = (name: string): HTMLInputElement => screen.getByRole<HTMLInputElement>("textbox", { name });
const shown = (): Promise<HTMLElement> => screen.findByRole("heading", { name: "追加の指定の下書き" });
const picker = (): HTMLElement => button(/^宛先/);
const focused = (): string => document.activeElement?.textContent ?? "";
const cancelButton = (): HTMLElement => button("取り消す");
const dialog = (): HTMLElement => screen.getByRole("alertdialog", { name: "この要求を取り消しますか" });

/** 一覧をキーで選ぶ。happy-dom は、マウスで押し下げてから離すまでの一覧の動きを再現できない */
async function pick({ user }: ReturnType<typeof liveSteer>, name: RegExp): Promise<void> {
  picker().focus();
  await user.keyboard("{Enter}");
  const option = await screen.findByRole("menuitemradio", { name });
  option.focus();
  await user.keyboard("{Enter}");
}

/** 決めた順に返す送る口 */
function sinkOf(...replies: readonly SteerResult[]): SteerSink & { readonly added: Addition[] } {
  const added: Addition[] = [];
  const rest = [...replies];
  return {
    added,
    add: (addition) => {
      added.push(addition);
      return Promise.resolve(rest.shift() ?? "recorded");
    },
  };
}

function held(): { readonly reply: Promise<SteerResult>; readonly release: (result: SteerResult) => void } {
  let release: (result: SteerResult) => void = () => undefined;
  const reply = new Promise<SteerResult>((resolve) => {
    release = resolve;
  });
  return {
    reply,
    release: (result) => {
      release(result);
    },
  };
}

describe("追加の指定を開いて送る", () => {
  it("頭の行から開き、宛先を選び、書いて送ると届いて、進捗のその要求へ戻れる", async () => {
    const steers = fakeSteerSink();
    const run = liveSteer(board, steers, { view: "progress" });
    await run.user.click(await screen.findByRole("link", { name: "追加で指定する" }));
    run.urlHash.change(urlOf(null));
    await shown();
    expect(screen.getByText("宛先を選んでください。")).toBeDefined();
    await pick(run, new RegExp(`^${TITLE}`));
    await waitFor(() => expect(picker().textContent).toBe(`宛先: ${TITLE}`));
    expect(screen.getByText("欲しい変化を書いてください。")).toBeDefined();
    await run.user.type(field(FIELD), "すぐ止める");
    await run.user.type(field(CONDITIONS), "1秒以内{enter}- 音も止まる");
    await run.user.click(button(ACT));
    expect(steers.added).toEqual([
      { kind: "steer", item, text: "すぐ止める\n\n受け入れの条件:\n- 1秒以内\n- 音も止まる" },
    ]);
    expect(await screen.findByText("追加しました。取り込むと、受け入れの条件に加わります。")).toBeDefined();
    expect(field(FIELD).value).toBe("");
    const seen = screen.getByRole("link", { name: "進捗で見る" });
    expect(seen.getAttribute("href")).toBe(formatRoute({ scope: ALL, item }));
  });

  it("引き出しから開くと、その要求が宛先になっていて、いまの追加の指定と条件が見える", async () => {
    const run = liveSteer(board, fakeSteerSink(), { view: "progress", item });
    await waitFor(() => expect(drawerIn(document)).not.toBeNull());
    const open = screen.getByRole("link", { name: "この要求に追加で指定する" });
    expect(open.getAttribute("href")).toBe(urlOf(item));
    run.urlHash.change(urlOf(item));
    await shown();
    expect(drawerIn(document)).toBeNull();
    expect(picker().textContent).toBe(`宛先: ${TITLE}`);
    expect(screen.getByRole("heading", { name: "この要求のいま" })).toBeDefined();
    expect(await screen.findByText("取り込みました")).toBeDefined();
    expect(screen.getByText("まだ取り込んでいません")).toBeDefined();
    expect(screen.getByRole("link", { name: "戻る" }).getAttribute("href")).toBe(formatRoute({ scope: ALL, item }));
  });

  it("次の周へは題を付けて送り、題が無い間は押せない", async () => {
    const steers = fakeSteerSink();
    const run = liveSteer(board, steers, { item: round });
    await shown();
    expect(screen.getByRole("heading", { name: "次の周へ回す要求" })).toBeDefined();
    expect(screen.getByText("題を書いてください。")).toBeDefined();
    await run.user.click(button(TO_ROUND));
    expect(steers.added).toEqual([]);
    await run.user.type(field("題"), "音を選べる");
    await run.user.type(field(FIELD), "大きさも");
    await run.user.click(button(TO_ROUND));
    expect(steers.added).toEqual([{ kind: "request", loop: base.key, title: "音を選べる", body: "大きさも" }]);
    expect(await screen.findByText("次の周へ送りました。カンバンの「受け付け」に出ています。")).toBeDefined();
  });

  it("字が多すぎると、超えた字数を出して押せない。字は切らない", async () => {
    const steers = fakeSteerSink();
    const run = liveSteer(board, steers, { item });
    await shown();
    await run.user.click(field(FIELD));
    await run.user.paste("あ".repeat(2003));
    expect(screen.getByText("2,000字までです。あと 3字減らしてください。")).toBeDefined();
    expect(field(FIELD).value).toHaveLength(2003);
    await run.user.click(button(ACT));
    expect(steers.added).toEqual([]);
  });

  it("要求の中身を読めない間も送れる", async () => {
    const steers = fakeSteerSink();
    const run = liveSteer(board, steers, { item, detail: () => ({ kind: "failed" }) });
    await shown();
    await run.user.type(field(FIELD), "すぐ止める");
    await run.user.click(button(ACT));
    expect(steers.added).toEqual([{ kind: "steer", item, text: "すぐ止める" }]);
  });

  it("キーボードだけで、開く・宛先・書く・送るができる", async () => {
    const steers = fakeSteerSink();
    const run = liveSteer(board, steers);
    await shown();
    picker().focus();
    await run.user.keyboard("{Enter}");
    await screen.findByRole("menuitemradio", { name: /^次の周の要求にする/ });
    await waitFor(() => expect(focused()).toContain("次の周の要求にする"));
    await run.user.keyboard("{Enter}");
    await waitFor(() => expect(document.activeElement).toBe(picker()));
    expect(picker().textContent).toBe("宛先: 次の周");
    await run.user.tab();
    expect(document.activeElement).toBe(field("題"));
    await run.user.keyboard("音を選べる");
    await run.user.tab();
    await run.user.tab();
    await run.user.tab();
    expect(document.activeElement).toBe(button(TO_ROUND));
    await run.user.keyboard("{Enter}");
    expect(steers.added).toEqual([{ kind: "request", loop: base.key, title: "音を選べる", body: "" }]);
  });
});

describe("下書き", () => {
  it("宛先を替えると字が付いて行き、行き先に書きかけがあればそれを残す", async () => {
    const run = liveSteer(board, fakeSteerSink(), { item });
    await shown();
    await run.user.type(field(FIELD), "すぐ止める");
    await pick(run, /^次の周の要求にする/);
    await waitFor(() => expect(picker().textContent).toBe("宛先: 次の周"));
    expect(field(FIELD).value).toBe("すぐ止める");
    run.urlHash.change(urlOf(item));
    await waitFor(() => expect(picker().textContent).toContain(TITLE));
    expect(field(FIELD).value).toBe("");
    await run.user.type(field(FIELD), "別の字");
    await pick(run, /^次の周の要求にする/);
    await waitFor(() => expect(picker().textContent).toBe("宛先: 次の周"));
    expect(field(FIELD).value).toBe("すぐ止める");
  });

  it("読み込み直しても残る", async () => {
    const prefs = fakePrefs();
    const run = liveSteer(board, fakeSteerSink(), { item, prefs });
    await shown();
    await run.user.type(field(FIELD), "すぐ止める");
    cleanup();
    liveSteer(board, fakeSteerSink(), { item, prefs });
    await shown();
    expect(field(FIELD).value).toBe("すぐ止める");
  });

  it("送っている間は欄も宛先も止まり、届くと空になる", async () => {
    const wait = held();
    const steers = fakeSteerSink(wait.reply);
    const run = liveSteer(board, steers, { item });
    await shown();
    await run.user.type(field(FIELD), "すぐ止める");
    await run.user.click(button(ACT));
    expect(screen.getByText("送っています")).toBeDefined();
    expect([field(FIELD), field(CONDITIONS)].map((one) => one.readOnly)).toEqual([true, true]);
    expect(picker().getAttribute("aria-disabled")).toBe("true");
    await run.user.type(field(FIELD), "もっと");
    await run.user.click(button(new RegExp(ACT)));
    expect(field(FIELD).value).toBe("すぐ止める");
    expect(steers.added).toHaveLength(1);
    wait.release("recorded");
    await screen.findByText(/^追加しました。/);
    expect(field(FIELD).value).toBe("");
    expect(field(FIELD).readOnly).toBe(false);
  });

  it("通らなければ字が残り、もう一度送れる", async () => {
    const steers = sinkOf("full", "recorded");
    const run = liveSteer(board, steers, { item });
    await shown();
    await run.user.type(field(FIELD), "すぐ止める");
    await run.user.click(button(ACT));
    expect((await screen.findByRole("alert")).textContent).toBe("この要求への追加の指定は20件までです。");
    expect(field(FIELD).value).toBe("すぐ止める");
    await run.user.click(button(ACT));
    await screen.findByText(/^追加しました。/);
    expect(steers.added).toHaveLength(2);
    expect(screen.queryByRole("alert")).toBeNull();
  });
});

describe("送れない宛先", () => {
  const refused = {
    closed: "もう PR になっているか、終わっているので、この要求には足せません。",
    publishing: "PR を作っているところなので、この要求には足せません。",
    full: "この要求への追加の指定は20件までです。",
    old_runner: "動いているループの版が古いので、追加できません。いまの版で再開すると使えます。",
    unknown: "この要求は見つかりません。宛先を選び直してください。",
  };
  for (const [word, text] of Object.entries(refused)) {
    it(`${word}: 訳を出して押せない。字は次の周へ持って行ける`, async () => {
      const steers = fakeSteerSink();
      const run = liveSteer(board, steers, { item, detail: refusedDetail(word) });
      await screen.findByText(text);
      await run.user.type(field(FIELD), "すぐ止める");
      expect(button(ACT).getAttribute("aria-disabled")).toBe("true");
      await run.user.click(button(ACT));
      expect(steers.added).toEqual([]);
      await run.user.click(button(SWITCH));
      await waitFor(() => expect(picker().textContent).toBe("宛先: 次の周"));
      expect(field(FIELD).value).toBe("すぐ止める");
      expect(screen.queryByText(text)).toBeNull();
      expect(focused()).toBe("追加の指定の下書き");
    });
  }

  it("次の周が無いループでは、次の周へ替えるボタンを出さない", async () => {
    liveSteer(boardWith(loopWith(base, { nextRound: false })), fakeSteerSink(), {
      item,
      detail: refusedDetail("full"),
    });
    await screen.findByText(refused.full);
    expect(screen.queryByRole("button", { name: SWITCH })).toBeNull();
  });

  it("板に無い要求の URL では、宛先を選ぶ形になり、押せない", async () => {
    liveSteer(board, fakeSteerSink(), { item: { loop: base.key, lane: "r9/無い" } });
    await screen.findByText("宛先を選んでください。");
    expect(picker().textContent).toBe("宛先を選ぶ");
    expect(button(ACT).getAttribute("aria-disabled")).toBe("true");
  });

  it("書いている間に要求が消えたら、見つからないと返り、字は残る", async () => {
    const run = liveSteer(board, sinkOf("unknown"), { item });
    await shown();
    await run.user.type(field(FIELD), "すぐ止める");
    await run.user.click(button(ACT));
    expect((await screen.findByRole("alert")).textContent).toBe(refused.unknown);
    expect(field(FIELD).value).toBe("すぐ止める");
  });

  const replies = {
    no_round: "このループには次の周がありません。",
    empty: "題か、欲しい変化を書いてください。",
    long: "題は120字、ほかは2,000字までです。減らしてください。",
  } as const;
  for (const word of ["no_round", "empty", "long"] as const) {
    it(`${word} が返ると、訳を出す`, async () => {
      const run = liveSteer(board, sinkOf(word), { item });
      await shown();
      await run.user.type(field(FIELD), "すぐ止める");
      await run.user.click(button(ACT));
      expect((await screen.findByRole("alert")).textContent).toBe(replies[word]);
    });
  }

  it("宛先が1つも無ければ、断りだけを出し、書いても押せない", async () => {
    const empty = boardWith(loopWith(base, { themes: [], nextRound: false }));
    const run = liveSteer(empty, fakeSteerSink());
    await screen.findByText("追加できる宛先がありません。進行中の要求も、次の周もありません。");
    await run.user.type(field(FIELD), "すぐ止める");
    expect(button(ACT).getAttribute("aria-disabled")).toBe("true");
    expect(screen.queryByText("宛先を選んでください。")).toBeNull();
  });
});

describe("合言葉の無い画面", () => {
  it("進捗と引き出しに、開くボタンも取り消すボタンも無い", async () => {
    liveSteer(board, fakeSteerSink(), { view: "progress", item, answering: false });
    await waitFor(() => expect(drawerIn(document)).not.toBeNull());
    expect(document.body.textContent).toContain(queuedTitle);
    expect(document.body.textContent).not.toContain("追加で指定する");
    expect(document.body.textContent).not.toContain("取り消す");
  });

  it("URL を直に開くと、1行の断りだけで、欄もボタンも無い", async () => {
    liveSteer(board, fakeSteerSink(), { item, answering: false });
    await screen.findByText("この画面からは追加できません。Loop Board を開き直してください。");
    expect(screen.queryByRole("textbox")).toBeNull();
    expect(screen.getByRole("link", { name: "戻る" })).toBeDefined();
  });
});

describe("次の周へ回す要求の取り消し", () => {
  const progress = async (steers: SteerSink, from: Board = board): Promise<ReturnType<typeof liveSteer>> => {
    const run = liveSteer(from, steers, { view: "progress" });
    await screen.findByRole("button", { name: "取り消す" });
    return run;
  };
  const open = async (run: ReturnType<typeof liveSteer>): Promise<void> => {
    await run.user.click(cancelButton());
    await waitFor(() => expect(within(dialog()).getByRole("button", { name: "取り消さずに戻る" })).toBeDefined());
  };

  it("カードのボタンはどの要求の物かを読み上げ、窓で確かめてから送る。届くと窓が閉じる", async () => {
    const steers = fakeSteerSink();
    const run = await progress(steers);
    expect(document.getElementById(cancelButton().getAttribute("aria-describedby") ?? "")?.textContent).toBe(
      queuedTitle,
    );
    await open(run);
    expect(dialog().textContent).toContain(`「${queuedTitle}」を、次の周へ回す要求から外します。`);
    expect(steers.added).toEqual([]);
    await run.user.click(within(dialog()).getByRole("button", { name: "取り消す" }));
    expect(steers.added).toEqual([cancelOf]);
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
  });

  it("戻ると何も送らず、開いたボタンへ焦点が戻る", async () => {
    const steers = fakeSteerSink();
    const run = await progress(steers);
    await open(run);
    await run.user.click(button("取り消さずに戻る"));
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    expect(steers.added).toEqual([]);
    expect(document.activeElement).toBe(cancelButton());
  });

  it("もう無い要求では「取り消す」が消え、閉じるだけになる。焦点は窓の中に残る", async () => {
    const run = await progress(sinkOf("gone"));
    await open(run);
    await run.user.click(within(dialog()).getByRole("button", { name: "取り消す" }));
    expect((await screen.findByRole("alert")).textContent).toBe("もう読まれたか、取り消してあります。");
    const body = dialog().querySelector<HTMLElement>(".lb-confirm");
    const names = within(body ?? dialog())
      .getAllByRole("button")
      .map(({ textContent }) => textContent);
    expect(names).toEqual(["閉じる"]);
    await waitFor(() => expect(dialog().contains(document.activeElement)).toBe(true));
  });

  it("ほかの理由で通らなければ、窓の中でもう一度送れる", async () => {
    const steers = sinkOf("failed", "recorded");
    const run = await progress(steers);
    await open(run);
    await run.user.click(within(dialog()).getByRole("button", { name: "取り消す" }));
    await screen.findByRole("alert");
    await run.user.click(within(dialog()).getByRole("button", { name: "取り消す" }));
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    expect(steers.added).toEqual([cancelOf, cancelOf]);
  });

  it("板から要求が消えても窓は残り、閉じると題へ焦点が移る", async () => {
    const run = await progress(fakeSteerSink());
    await open(run);
    run.poll(boardWith(loopWith(base, { queued: [] })));
    await waitFor(() => expect(document.querySelector(".lb-card .lb-outline")).toBeNull());
    expect(dialog().textContent).toContain(queuedTitle);
    await run.user.click(button("取り消さずに戻る"));
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    expect(document.activeElement?.getAttribute("aria-level")).toBe("1");
  });

  it("終わったループに残った要求も見えて、読まれないと分かり、取り消せる", async () => {
    const steers = fakeSteerSink();
    const ended = boardWith(
      loopWith(base, {
        round: { ...base.round, phase: "closed" },
        turns: 0,
        nextRound: false,
        themes: [],
      }),
    );
    const run = liveSteer(ended, steers, { view: "progress", scope: { kind: "loop", key: base.key } });
    await screen.findByText("次の周が無いので、読まれません。");
    await open(run);
    await run.user.click(within(dialog()).getByRole("button", { name: "取り消す" }));
    expect(steers.added).toEqual([cancelOf]);
  });
});

describe("焦点と、緑のボタン", () => {
  const main = (): HTMLElement => screen.getByRole("main");

  it("画面へ入ると題へ移り、出ても題へ移る", async () => {
    const run = liveSteer(board, fakeSteerSink(), { view: "progress" });
    const opener = await screen.findByRole("link", { name: "追加で指定する" });
    opener.focus();
    run.urlHash.change(urlOf(null));
    await shown();
    expect(focused()).toBe("追加で指定する");
    expect(document.activeElement?.getAttribute("aria-level")).toBe("1");
    screen.getByRole("link", { name: "戻る" }).focus();
    run.urlHash.change(formatRoute({ scope: ALL, item: null }));
    await waitFor(() => expect(main().getAttribute("data-view")).not.toBe("steer"));
    expect(document.activeElement?.getAttribute("aria-level")).toBe("1");
  });

  it("引き出しから入ると、引き出しが閉じた後に題へ移る", async () => {
    const run = liveSteer(board, fakeSteerSink(), { view: "progress", item });
    await waitFor(() => expect(drawerIn(document)).not.toBeNull());
    screen.getByRole("link", { name: "この要求に追加で指定する" }).focus();
    run.urlHash.change(urlOf(item));
    await waitFor(() => expect(focused()).toBe("追加で指定する"));
  });

  it("書いている途中に板が替わっても、欄から焦点を奪わない", async () => {
    const run = liveSteer(board, fakeSteerSink(), { item });
    await shown();
    await run.user.type(field(FIELD), "すぐ");
    run.poll(board);
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(document.activeElement).toBe(field(FIELD));
  });

  it("対応待ちの行は追加の指定の画面には出さない", async () => {
    liveSteer(board, fakeSteerSink(), { item });
    await shown();
    expect(document.querySelector(".lb-attention")).toBeNull();
  });
});
