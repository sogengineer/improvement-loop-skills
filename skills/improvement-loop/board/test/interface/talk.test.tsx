import { cleanup, createEvent, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { FreeText } from "@/contract/free-text";
import type { LoopBoard, SteerResult, TalkLost, TalkReply } from "@/contract/loop-board.types";
import { formatRoute, type Item, ROUND_LANE } from "@/domain/route";
import { LINE_LIMIT, TALK_LIMIT } from "@/domain/talk";
import { boardWith, loopWith, runningRound } from "../support/boards";
import { fakePrefs, fakeSteerSink, refusedDetail } from "../support/fakes";
import { button, liveSteer } from "../support/live-board";

afterEach(cleanup);

const board = runningRound();
const base = ((): LoopBoard => {
  const [loop] = board.loops;
  if (loop?.kind !== "read") {
    throw new Error("見本のループが読めない");
  }
  return loop;
})();
const lane = base.themes.find(({ steers }) => steers === 1)?.lane ?? "";
const item: Item = { loop: base.key, lane };
const round: Item = { loop: base.key, lane: ROUND_LANE };
const TITLE = "オフラインの読み取りの間も利用者の「やめる」ですぐ止める";
const FIELD = "欲しい変化";
const CONDITIONS = "受け入れの条件（1行に1つ・任意）";
const ACT = "この要求に追加する";
const WAITING = "考えています（長いと1分ほどかかります）";
const OPENING = "この要求の進み具合と記録を読めます。何を足しましょうか。";
const BACK = "1つ前の下書きに戻す";
const SWITCH = "宛先を次の周に替える";

type Run = ReturnType<typeof liveSteer>;

const field = (name: string): HTMLInputElement => screen.getByRole<HTMLInputElement>("textbox", { name });
const composer = (): HTMLElement => screen.getByLabelText("AI に伝えること");
const typed = (): string => composer().textContent ?? "";
const picker = (): HTMLElement => button(/^宛先/);
const log = (): HTMLElement => screen.getByRole("log", { name: "AI との会話" });
const lines = (): readonly string[] =>
  within(log())
    .getAllByRole("article")
    .map((one) => one.textContent ?? "");
const isHeld = (one: HTMLElement): boolean => one.getAttribute("aria-disabled") === "true";
const shown = (): Promise<HTMLElement> => screen.findByRole("log");
const mendedCount = (): number => screen.queryAllByText("直しました").length;

/** happy-dom は contenteditable への打鍵を字にしないので、字を置いてから入力を知らせる */
function write(text: string): void {
  composer().focus();
  composer().textContent = text;
  fireEvent.input(composer());
}

const enter = (over: Readonly<Record<string, unknown>> = {}): void => {
  fireEvent.keyDown(composer(), { key: "Enter", ...over });
};

const said = (say: string, change: string, criteria: readonly string[] = [], title = ""): TalkReply => ({
  kind: "said",
  say,
  draft: { title, change, criteria },
});

/** 書いて送り、返事が並ぶまで待つ */
async function exchange({ talks }: Run, text: string, reply: TalkReply): Promise<void> {
  const call = talks.asked.length;
  write(text);
  enter();
  await screen.findByText(WAITING);
  talks.reply(call, reply);
  await waitFor(() => expect(screen.queryByText(WAITING)).toBeNull());
}

async function pick({ user }: Run, name: RegExp): Promise<void> {
  picker().focus();
  await user.keyboard("{Enter}");
  const option = await screen.findByRole("menuitemradio", { name });
  option.focus();
  await user.keyboard("{Enter}");
}

async function open(given: Parameters<typeof liveSteer>[2] = {}, steers = fakeSteerSink()): Promise<Run> {
  const run = liveSteer(board, steers, { item, ...given });
  await shown();
  return run;
}

describe("会話で下書きを書く", () => {
  it("送ると「考えています」が出て、返事が並び、下書きが替わって「直しました」が付く", async () => {
    const run = await open();
    expect(lines()).toEqual([`AI${OPENING}`]);
    await run.user.type(field(FIELD), "止める");
    write("  すぐ止めて  ");
    enter();
    expect(await screen.findByText(WAITING)).toBeDefined();
    expect(lines()).toEqual([`AI${OPENING}`, "あなたすぐ止めて"]);
    expect(typed()).toBe("");
    expect(run.talks.asked).toEqual([
      {
        item,
        talk: [{ from: "human", text: "すぐ止めて" }],
        draft: { title: "", change: "止める", criteria: "" },
      },
    ]);
    run.talks.reply(0, said("条件を足しました", "すぐ止める", ["1秒以内", "鳴り直さない"]));
    await screen.findByText("条件を足しました");
    expect(lines()).toEqual([`AI${OPENING}`, "あなたすぐ止めて", "AI条件を足しました"]);
    expect(field(FIELD).value).toBe("すぐ止める");
    expect(field(CONDITIONS).value).toBe("1秒以内\n鳴り直さない");
    expect(mendedCount()).toBe(2);
    expect(screen.queryByText(WAITING)).toBeNull();
    await run.user.type(field(FIELD), "。");
    expect(mendedCount()).toBe(1);
  });

  it("2回目は、前の文も一緒に送る", async () => {
    const run = await open();
    await exchange(run, "すぐ止めて", said("直しました。ほかには", "すぐ止める"));
    write("音も");
    enter();
    await screen.findByText(WAITING);
    expect(run.talks.asked[1]).toEqual({
      item,
      talk: [
        { from: "human", text: "すぐ止めて" },
        { from: "ai", text: "直しました。ほかには" },
        { from: "human", text: "音も" },
      ],
      draft: { title: "", change: "すぐ止める", criteria: "" },
    });
  });

  it("質問への答えのように下書きが替わらなければ、「直しました」も「下書きを見る」も出さない", async () => {
    const run = await open();
    await exchange(run, "いまどこまで", said("実装の途中です", ""));
    expect(mendedCount()).toBe(0);
    expect(screen.queryByRole("button", { name: "下書きを見る" })).toBeNull();
    expect(screen.queryByRole("button", { name: BACK })).toBeNull();
  });

  it("次の周では、題も会話で書ける", async () => {
    const run = await open({ item: round });
    expect(lines()).toEqual(["AIこのループの記録とコードを読めます。次の周で何をしたいですか。"]);
    await exchange(run, "音を選びたい", said("作りました", "3つから選ぶ", [], "音を選べる"));
    expect(field("題").value).toBe("音を選べる");
    expect(mendedCount()).toBe(2);
  });

  it("宛先が無い間は、宛先を選ぶように言い、書けない", async () => {
    const run = await open({ item: null });
    expect(lines()).toEqual(["AIどの要求に足すかを、下の「宛先」で選んでください。"]);
    expect(isHeld(composer())).toBe(true);
    expect(isHeld(button("送る"))).toBe(true);
    await pick(run, new RegExp(`^${TITLE}`));
    await waitFor(() => expect(lines()).toEqual([`AI${OPENING}`]));
    expect(isHeld(composer())).toBe(false);
  });

  it("日本語の変換の途中の Enter では送らず、変換の確定も止めない", async () => {
    const run = await open();
    const press = (): boolean => {
      const event = createEvent.keyDown(composer(), { key: "Enter", isComposing: true });
      fireEvent(composer(), event);
      return event.defaultPrevented;
    };
    expect(press()).toBe(false);
    write("とめて");
    expect(press()).toBe(false);
    enter({ shiftKey: true });
    expect(run.talks.asked).toEqual([]);
    expect(typed()).toBe("とめて");
    enter();
    expect(run.talks.asked).toHaveLength(1);
  });
});

describe("返事を待つ間", () => {
  it("書く物も宛先も「追加する」も止まり、「やめる」で字が戻り、後から届いた返りは出ない", async () => {
    const steers = fakeSteerSink();
    const run = await open({}, steers);
    await exchange(run, "すぐ止めて", said("直した", "すぐ止める"));
    write("音も");
    enter();
    await screen.findByText(WAITING);
    expect([composer(), picker(), button(ACT), button(BACK), button("新しく始める")].map(isHeld)).toEqual(
      Array.from({ length: 5 }, () => true),
    );
    expect([field(FIELD), field(CONDITIONS)].map((one) => one.readOnly)).toEqual([true, true]);
    expect(screen.getByText("AI の返事を待っています")).toBeDefined();
    expect(screen.queryByRole("button", { name: "下書きを見る" })).toBeNull();
    await run.user.click(button(ACT));
    await run.user.click(picker());
    expect(picker().getAttribute("aria-expanded")).toBe("false");
    expect(steers.added).toEqual([]);
    await run.user.click(button("やめる"));
    expect(run.talks.stopped).toEqual([1]);
    await waitFor(() => expect(typed()).toBe("音も"));
    expect(screen.queryByText(WAITING)).toBeNull();
    run.talks.reply(1, said("遅い返事", "別の字"));
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(screen.queryByText("遅い返事")).toBeNull();
    expect(field(FIELD).value).toBe("すぐ止める");
    enter();
    expect(run.talks.asked).toHaveLength(3);
  });

  it("送れない宛先でも、待つ間は「宛先を次の周に替える」を止め、返事の後は会話と下書きが一緒に移る", async () => {
    const run = await open({ detail: refusedDetail("full") });
    const toRound = await screen.findByRole("button", { name: SWITCH });
    const chosen = (): string | null => button(/^宛先: /).textContent;
    await run.user.type(field(FIELD), "止める");
    write("すぐ止めて");
    enter();
    await screen.findByText(WAITING);
    expect(isHeld(toRound)).toBe(true);
    await run.user.click(toRound);
    expect(chosen()).toBe(`宛先: ${TITLE}`);
    run.talks.reply(0, said("直した", "すぐ止める"));
    await screen.findByText("直した");
    expect(isHeld(toRound)).toBe(false);
    await run.user.click(toRound);
    await waitFor(() => expect(chosen()).toBe("宛先: 次の周"));
    expect(field(FIELD).value).toBe("すぐ止める");
    expect(lines()).toHaveLength(3);
  });

  it("「追加する」を送っている間は、会話も書けず、送れなくなった宛先を次の周にも替えられない", async () => {
    let release: (result: SteerResult) => void = () => undefined;
    const reply = new Promise<SteerResult>((resolve) => {
      release = resolve;
    });
    let refused = "";
    const run = await open({ detail: (at) => refusedDetail(refused)(at) }, fakeSteerSink(reply));
    await exchange(run, "すぐ止めて", said("直した", "すぐ止める"));
    await run.user.click(button(ACT));
    expect([composer(), picker(), button(BACK), button("新しく始める")].map(isHeld)).toEqual([true, true, true, true]);
    refused = "full";
    run.poll(board);
    expect(isHeld(await screen.findByRole("button", { name: SWITCH }))).toBe(true);
    release("recorded");
    await screen.findByText(/^追加しました。/);
    expect([composer(), button(SWITCH)].map(isHeld)).toEqual([false, false]);
  });
});

describe("返事を受け取れない", () => {
  const texts: Readonly<Record<TalkLost, string>> = {
    busy: "このループは、ほかの画面で返事を待っています。終わってから送ってください。",
    gone: "この要求が見つかりません。画面を読み込み直してください。",
    failed: "返事を受け取れませんでした。もう一度送れます。",
    late: "3分待っても返事が来ませんでした。もう一度送れます。",
    refused: "送れませんでした。画面を読み込み直してください。",
    unreachable: "Loop Board につながりません。起こし直して、画面を読み込み直してから送ってください",
  };
  const words = ["busy", "gone", "failed", "late", "refused", "unreachable"] as const;
  for (const result of words) {
    it(`${result}: 訳を出し、字が欄に戻り、もう一度送れる`, async () => {
      const run = await open();
      await exchange(run, "すぐ止めて", { kind: "lost", result, why: null });
      expect(screen.getByRole("alert").textContent).toBe(texts[result]);
      expect(typed()).toBe("すぐ止めて");
      expect(lines()).toHaveLength(1);
      await run.user.click(button("送る"));
      expect(run.talks.asked).toHaveLength(2);
      expect(screen.queryByRole("alert")).toBeNull();
      run.talks.reply(1, said("直した", "すぐ止める"));
      await screen.findByText("直した");
      expect(typed()).toBe("");
    });
  }

  it("Claude の知らせがあれば、そのまま添える", async () => {
    const run = await open();
    await exchange(run, "すぐ止めて", { kind: "lost", result: "failed", why: new FreeText("limit reached") });
    expect(screen.getByRole("alert").textContent).toBe(`${texts.failed}Claude の知らせ: limit reached`);
    write("書き直す");
    expect(screen.queryByRole("alert")).toBeNull();
  });
});

describe("下書きを戻す・会話を新しく始める", () => {
  it("「1つ前の下書きに戻す」は押すたびに入れ替わり、焦点はボタンに残る", async () => {
    const run = await open();
    await run.user.type(field(FIELD), "止める");
    await exchange(run, "すぐ止めて", said("直した", "すぐ止める"));
    await run.user.click(button(BACK));
    expect(field(FIELD).value).toBe("止める");
    expect(mendedCount()).toBe(0);
    expect(document.activeElement).toBe(button(BACK));
    await run.user.click(button(BACK));
    expect(field(FIELD).value).toBe("すぐ止める");
  });

  it("「新しく始める」は会話だけを消し、下書きと書きかけは残す。焦点は入力欄へ移る", async () => {
    const run = await open();
    expect(screen.queryByRole("button", { name: "新しく始める" })).toBeNull();
    await exchange(run, "すぐ止めて", said("直した", "すぐ止める"));
    write("書きかけ");
    await run.user.click(button("新しく始める"));
    expect(lines()).toHaveLength(1);
    expect(field(FIELD).value).toBe("すぐ止める");
    expect(typed()).toBe("書きかけ");
    expect(screen.queryByRole("button", { name: "新しく始める" })).toBeNull();
    expect(document.activeElement).toBe(composer());
  });

  it("読み込み直しても、会話も書きかけも下書きも残る", async () => {
    const prefs = fakePrefs();
    const run = await open({ prefs });
    await exchange(run, "すぐ止めて", said("直した", "すぐ止める"));
    write("書きかけ");
    const before = lines();
    cleanup();
    await open({ prefs });
    expect(lines()).toEqual(before);
    expect(typed()).toBe("書きかけ");
    expect(field(FIELD).value).toBe("すぐ止める");
    expect(button(BACK)).toBeDefined();
  });
});

describe("記録するのは「追加する」だけ", () => {
  it("会話・戻す・新しく始めるでは何も送らず、「追加する」が届くと会話も下書きも消える", async () => {
    const steers = fakeSteerSink();
    const run = await open({}, steers);
    await exchange(run, "すぐ止めて", said("直した", "すぐ止める", ["1秒以内"]));
    await run.user.click(button(BACK));
    await run.user.click(button(BACK));
    await run.user.click(button("新しく始める"));
    await exchange(run, "音も", said("音も足した", "すぐ止める。音も", ["1秒以内"]));
    expect(steers.added).toEqual([]);
    write("書きかけ");
    await run.user.click(button(ACT));
    expect(steers.added).toEqual([{ kind: "steer", item, text: "すぐ止める。音も\n\n受け入れの条件:\n- 1秒以内" }]);
    await screen.findByText(/^追加しました。/);
    expect(lines()).toEqual([`AI${OPENING}`]);
    expect([typed(), field(FIELD).value, field(CONDITIONS).value]).toEqual(["", "", ""]);
    expect(run.talks.asked).toHaveLength(2);
  });

  it("宛先を替えると会話と下書きが一緒に移り、行き先に書きかけがあればどちらも残る", async () => {
    const run = await open();
    await exchange(run, "すぐ止めて", said("直した", "すぐ止める"));
    await pick(run, /^次の周の要求にする/);
    await waitFor(() => expect(picker().textContent).toBe("宛先: 次の周"));
    expect(lines().slice(1)).toEqual(["あなたすぐ止めて", "AI直した"]);
    expect(field(FIELD).value).toBe("すぐ止める");
    run.urlHash.change(formatRoute({ scope: { kind: "all" }, view: "steer", item }));
    await waitFor(() => expect(picker().textContent).toContain(TITLE));
    expect([lines().length, field(FIELD).value]).toEqual([1, ""]);
    write("別の話");
    await pick(run, /^次の周の要求にする/);
    await waitFor(() => expect(picker().textContent).toBe("宛先: 次の周"));
    expect(lines().slice(1)).toEqual(["あなたすぐ止めて", "AI直した"]);
    expect(typed()).toBe("");
    await pick(run, new RegExp(`^${TITLE}`));
    await waitFor(() => expect(typed()).toBe("別の話"));
    expect(lines()).toHaveLength(1);
  });
});

describe("送れない字の量", () => {
  const press = (): boolean => {
    const event = createEvent.keyDown(composer(), { key: "Enter" });
    fireEvent(composer(), event);
    return event.defaultPrevented;
  };

  it("字が多いと、超えた字数を出し、Enter でも書いた字が消えない", async () => {
    const run = await open();
    const long = "あ".repeat(TALK_LIMIT + 3);
    write(long);
    expect(screen.getByText("3字多いので、短くしてください。")).toBeDefined();
    expect(press()).toBe(true);
    expect(typed()).toBe(long);
    expect(isHeld(button("送る"))).toBe(true);
    expect(run.talks.asked).toEqual([]);
    write("短く");
    await exchange(run, "短く", said("はい", ""));
    write(long);
    expect(screen.getByText("7字多いので、短くするか、新しく始めてください。")).toBeDefined();
  });

  it("20往復では、新しく始めるように言い、Enter でも書いた字が消えない", async () => {
    const prefs = fakePrefs();
    const full = Array.from({ length: LINE_LIMIT }, (_, i) => ({
      from: i % 2 === 0 ? ("human" as const) : ("ai" as const),
      text: `文${String(i)}`,
    }));
    prefs.writeTalks({
      [JSON.stringify([item.loop, item.lane])]: { lines: full, input: "", before: null, mended: [] },
    });
    const run = await open({ prefs });
    expect(lines()).toHaveLength(LINE_LIMIT + 1);
    const text = "会話が長くなりました。続きは新しく始めてください。下書きは残ります。";
    expect(screen.getByText(text)).toBeDefined();
    write("まだある");
    expect(press()).toBe(true);
    expect(typed()).toBe("まだある");
    expect(run.talks.asked).toEqual([]);
    await run.user.click(button("新しく始める"));
    expect(screen.queryByText(text)).toBeNull();
    enter();
    expect(run.talks.asked).toHaveLength(1);
  });
});

describe("形の出し分け", () => {
  it("会話のできないループでは、会話の欄を出さず、宛先といまを左に並べる", async () => {
    liveSteer(boardWith(loopWith(base, { talks: false })), fakeSteerSink(), { item });
    await screen.findByRole("heading", { name: "この要求のいま" });
    expect(screen.queryByRole("log")).toBeNull();
    expect(screen.queryByLabelText("AI に伝えること")).toBeNull();
    expect(screen.queryByText("会話に合わせて書き替わります")).toBeNull();
  });

  it("「この要求のいま」は畳んであり、閉じたままで様子とループの名が読め、開くと前の指定が見える", async () => {
    const run = await open();
    const fold = button(/^この要求のいま/);
    expect(fold.getAttribute("aria-expanded")).toBe("false");
    expect(fold.textContent).toContain(base.project.name);
    fold.focus();
    await run.user.keyboard("{Enter}");
    expect(fold.getAttribute("aria-expanded")).toBe("true");
    expect(await screen.findByText("取り込みました")).toBeDefined();
    expect(screen.queryAllByRole("heading", { name: "この要求のいま" })).toEqual([]);
  });

  it("次の周では、回す要求の件数を出す", async () => {
    await open({ item: round });
    expect(button(/^次の周へ回す要求/).textContent).toContain("1件");
  });
});

describe("焦点", () => {
  it("送るボタンが「やめる」に替わったら入力欄へ、「やめる」を押しても入力欄へ移る", async () => {
    const run = await open();
    write("すぐ止めて");
    await run.user.click(button("送る"));
    await waitFor(() => expect(document.activeElement).toBe(composer()));
    await run.user.click(button("やめる"));
    await waitFor(() => expect(document.activeElement).toBe(composer()));
    expect(typed()).toBe("すぐ止めて");
  });

  it("返事が来ても、ほかへ移した焦点も、どこにも無い焦点も動かさない", async () => {
    const run = await open();
    const back = screen.getByRole("link", { name: "戻る" });
    for (const [call, move] of [() => back.focus(), () => back.blur()].entries()) {
      write(`文${String(call)}`);
      enter();
      await screen.findByText(WAITING);
      composer().blur();
      move();
      const held = document.activeElement;
      run.talks.reply(call, said(`返事${String(call)}`, "すぐ止める"));
      await screen.findByText(`返事${String(call)}`);
      expect(document.activeElement).toBe(held);
    }
  });

  it("「やめる」に焦点がある間に返事が来たら、入力欄へ移る", async () => {
    const run = await open();
    write("すぐ止めて");
    enter();
    await screen.findByText(WAITING);
    button("やめる").focus();
    run.talks.reply(0, said("直した", "すぐ止める"));
    await screen.findByText("直した");
    await waitFor(() => expect(document.activeElement).toBe(composer()));
  });

  it("「下書きを見る」で、下書きの見出しへ移る", async () => {
    const run = await open();
    await exchange(run, "すぐ止めて", said("直した", "すぐ止める"));
    await run.user.click(button("下書きを見る"));
    expect(document.activeElement).toBe(screen.getByRole("heading", { name: "追加の指定の下書き" }));
  });

  it("キーボードだけで、宛先・書く・送る・やめる・送る・戻す・追加するができる", async () => {
    const steers = fakeSteerSink();
    const run = await open({ item: null }, steers);
    const { user, talks } = run;
    const tabTo = async (target: () => HTMLElement): Promise<void> => {
      for (let i = 0; i < 30 && document.activeElement !== target(); i++) {
        await user.tab();
      }
      expect(document.activeElement).toBe(target());
    };
    await tabTo(picker);
    await user.keyboard("{Enter}");
    (await screen.findByRole("menuitemradio", { name: new RegExp(`^${TITLE}`) })).focus();
    await user.keyboard("{Enter}");
    await waitFor(() => expect(picker().textContent).toContain(TITLE));
    await tabTo(composer);
    write("すぐ止めて");
    enter();
    await screen.findByText(WAITING);
    expect(document.activeElement).toBe(composer());
    await tabTo(() => button("やめる"));
    await user.keyboard("{Enter}");
    await waitFor(() => expect(document.activeElement).toBe(composer()));
    await tabTo(() => button("送る"));
    await user.keyboard("{Enter}");
    talks.reply(1, said("直した", "すぐ止める"));
    await screen.findByText("直した");
    expect(document.activeElement).toBe(composer());
    await tabTo(() => button(BACK));
    await user.keyboard("{Enter}");
    expect(field(FIELD).value).toBe("");
    await user.keyboard("{Enter}");
    expect(field(FIELD).value).toBe("すぐ止める");
    await tabTo(() => button(ACT));
    await user.keyboard("{Enter}");
    expect(steers.added).toEqual([{ kind: "steer", item, text: "すぐ止める" }]);
  });
});
