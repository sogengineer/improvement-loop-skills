// @vitest-environment happy-dom
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, describe, expect, it, vi } from "vitest";
import { boardSession } from "@/application/use-cases/board-session.use-case";
import type { Board, LoopBoard, Pulls } from "@/contract/loop-board.types";
import { formatRoute, type Item, type Route, type Scope, viewOf } from "@/domain/route";
import { TALK_LIMIT } from "@/domain/talk";
import { BoardRoot } from "@/interface/app/BoardRoot";
import { PrBody } from "@/interface/parts/PrBody";
import {
  appPullWith,
  boardWith,
  loopOf,
  loopWith,
  NOW,
  prWith,
  runningRound,
  themeOf,
  themePullsWith,
} from "../support/boards";
import {
  fakeAnswerSink,
  fakeChangeSink,
  fakeClock,
  fakeLanguage,
  fakeLocation,
  fakeNotifier,
  fakePrefs,
  fakeSource,
  fakeSteerSink,
  fakeTalkSink,
} from "../support/fakes";

const closers: (() => void)[] = [];

afterEach(() => {
  for (const close of closers.splice(0)) {
    close();
  }
});

function draw(node: ReactNode): HTMLElement {
  const place = document.createElement("div");
  document.body.append(place);
  const root = createRoot(place);
  root.render(node);
  closers.push(() => {
    root.unmount();
    place.remove();
  });
  return place;
}

const REPO = "example/ouchi-app";
const base = loopOf("scene2");
const asking = themeOf(base, "asking");
const waiting = {
  ...themeOf(base, "awaiting_merge"),
  lane: "a",
  prs: [prWith({ number: 1, url: `https://github.com/${REPO}/pull/1` })],
};
const mergeable = boardWith(loopWith(base, { themes: [waiting], past: [] }));
const merging: Item = { loop: base.key, lane: waiting.lane };
const seen = { repo: REPO, number: 1, base: "main", head: "seen" };

const round = runningRound();
const steered = round.loops.find((loop): loop is LoopBoard => loop.kind === "read");
const steerItem: Item = {
  loop: steered?.key ?? "",
  lane: steered?.themes.find(({ steers }) => steers === 1)?.lane ?? "",
};

const pullsAt = (head: string): Pulls => ({
  schema: 2,
  unknown: [],
  canMerge: true,
  merging: null,
  pulls: [appPullWith({ ...seen, ...merging, head })],
});

/** 新設: 開く画面（流用しない） */
type Given = {
  readonly item?: Item | null;
  readonly scope?: Scope;
  readonly view?: Route["view"];
};

/** 本物の手順と reducer で画面を動かし、送った物を口ごとに残す。push は、別の先頭のコミットを届ける */
function open(board: Board, { item = null, scope = { kind: "all" }, view }: Given = {}) {
  const answers = fakeAnswerSink("recorded", true);
  const changes = fakeChangeSink("recorded");
  const steers = fakeSteerSink();
  const talks = fakeTalkSink();
  const waits: (() => void)[] = [];
  let head = seen.head;
  const source = fakeSource([{ kind: "ok", board }]);
  const session = boardSession({
    source: {
      ...source,
      fetchPulls: () => Promise.resolve({ kind: "ok", pulls: pullsAt(head) }),
      fetchThemePulls: () =>
        Promise.resolve({
          kind: "ok",
          pulls: themePullsWith({ ...pullsAt(head).pulls[0], body: "", runs: [] }),
        }),
    },
    clock: { ...fakeClock(NOW), wait: () => new Promise<void>((resolve) => waits.push(resolve)) },
    prefs: fakePrefs(),
    notifier: fakeNotifier("unsupported"),
    urlHash: fakeLocation(formatRoute({ scope, item, ...viewOf(view) })),
    answers,
    changes,
    steers,
    talks,
    language: fakeLanguage(),
  });
  draw(<BoardRoot session={session} />);
  const push = (next: string): void => {
    head = next;
    for (const go of waits.splice(0)) {
      go();
    }
  };
  const sent = (): readonly unknown[] => [...answers.sent, ...changes.sent, ...steers.added];
  return { sent, talks, push };
}

const WINDOW = "dialog[open][role='alertdialog']";

/** 押せるようになるまで待って返す。inWindow は、開いている確認の窓の中だけを探す */
const button = (name: string, inWindow = false): Promise<HTMLElement> =>
  vi.waitFor(() => {
    const found = [...document.querySelectorAll<HTMLElement>("button")].find(
      (one) =>
        (one.getAttribute("aria-label") ?? one.textContent) === name &&
        (one.closest(WINDOW) !== null) === inWindow &&
        !one.matches("[disabled], [aria-disabled='true']"),
    );
    if (found === undefined) {
      throw new Error(`「${name}」のボタンが無い`);
    }
    return found;
  });

const field = <T extends HTMLElement>(selector: string): Promise<T> =>
  vi.waitFor(() => {
    const found = document.querySelector<T>(selector);
    if (found === null) {
      throw new Error(`${selector} が無い`);
    }
    return found;
  });

const CONFIRMED = [
  {
    name: "ループを止める",
    start: () => open(boardWith(base), { scope: { kind: "loop", key: base.key } }),
    ask: "ループを止める",
    back: "止めずに戻る",
    act: "ループを止める",
    want: { loop: base.key, request: { kind: "instruct", instruction: "halt", lane: "" } },
  },
  {
    name: "テーマをやめる（同じレーンの名を持つ別のループではなく、開いたループへ）",
    start: () => open(boardWith(base, loopWith(base, { key: "twin" })), { item: { loop: "twin", lane: asking.lane } }),
    ask: "このテーマをやめる",
    back: "やめずに戻る",
    act: "このテーマをやめる",
    want: {
      loop: "twin",
      request: { kind: "instruct", instruction: "abandon", lane: asking.turns[0]?.lane, at: asking.turns[0]?.at },
    },
  },
  {
    name: "次の周へ回す要求の取り消し",
    start: () => open(round),
    ask: "取り消す",
    back: "取り消さずに戻る",
    act: "取り消す",
    want: { kind: "cancel", loop: steerItem.loop, name: steered?.queued[0]?.name },
  },
  {
    name: "マージ（窓を開いた後に別のコミットが届いても、窓を開いた時に見た物）",
    start: () => open(mergeable, { item: merging, view: "done" }),
    ask: "マージする",
    back: "やめる",
    act: "マージする",
    want: { kind: "merge", targets: [{ item: merging, pulls: [seen] }] },
  },
] as const;

describe("画面から送る操作の守り", () => {
  it.each(CONFIRMED)("確認の窓の中で押すまで送らない: $name", async ({ start, ask, back, act, want }) => {
    const run = start();
    await userEvent.click(await button(ask));
    await userEvent.click(await button(back, true));
    await vi.waitFor(() => expect(document.querySelector(WINDOW)).toBeNull());
    expect(run.sent()).toEqual([]);
    await userEvent.click(await button(ask));
    const confirm = await button(act, true);
    run.push("later");
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(run.sent()).toEqual([]);
    await userEvent.click(confirm);
    expect(run.sent()).toEqual([want]);
  });

  it("会話の欄は、変換の途中の Enter で送らず、送れない長さの字を Enter で消さない", async () => {
    const run = open(round, { item: steerItem, view: "steer" });
    const input = await field(".lb-talk-box [contenteditable='true']");
    const write = (text: string): void => {
      input.textContent = text;
      input.dispatchEvent(new InputEvent("input", { bubbles: true }));
    };
    const enter = async (isComposing: boolean): Promise<void> => {
      await new Promise((resolve) => setTimeout(resolve, 20));
      input.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true, cancelable: true, isComposing }));
      await new Promise((resolve) => setTimeout(resolve, 20));
    };
    write("とめて");
    await enter(true);
    expect(run.talks.asked).toEqual([]);
    expect(input.textContent).toBe("とめて");
    const long = "あ".repeat(TALK_LIMIT + 1);
    write(long);
    await enter(false);
    expect(run.talks.asked).toEqual([]);
    expect(input.textContent).toBe(long);
    write("とめて");
    await enter(false);
    expect(run.talks.asked).toHaveLength(1);
  });

  it("PR の本文の生の HTML と、http でない宛先は、押せる形にも要素にもしない", async () => {
    const targets = ["javascript:alert(1)", "java&#115;cript:alert(1)", "data:text/html,x", "//example.com/x", "#here"];
    const body = [
      "[外](https://example.com/ok)",
      ...targets.map((target) => `[字](${target}) ![絵](${target}) <${target}>`),
      '<a href="javascript:alert(1)">x</a><img src=x onerror=alert(1)><script>alert(1)</script>',
    ].join("\n\n");
    const root = draw(<PrBody parts={themePullsWith({ body }).pulls[0]?.body ?? []} url={null} top={4} />);
    await vi.waitFor(() => expect(root.querySelector("a")).not.toBeNull());
    expect([...root.querySelectorAll("a")].map((a) => a.getAttribute("href"))).toEqual(["https://example.com/ok"]);
    expect(root.querySelector("img, script, [onerror]")).toBeNull();
  });
});
