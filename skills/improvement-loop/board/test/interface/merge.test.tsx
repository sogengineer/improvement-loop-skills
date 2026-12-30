import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { Board, ChangeResult, MergeResult, Pulls, Theme } from "@/contract/loop-board.types";
import type { PullFetch } from "@/domain/poll-plan";
import type { Item } from "@/domain/route";
import type { ActWhy, PullActs } from "@/domain/views/pull-acts.view";
import { MergeNote } from "@/interface/parts/MergeNote";
import { PullFoot, PullTools } from "@/interface/parts/PullActions";
import { appPullWith, boardWith, loopOf, loopWith, NOW, prWith, themeOf, themePullsWith } from "../support/boards";
import { fakeChangeSink } from "../support/fakes";
import { drawerIn, liveDone } from "../support/live-board";

afterEach(cleanup);

const REPO = "example/ouchi-app";
const urlOf = (number: number, repo = REPO): string => `https://github.com/${repo}/pull/${String(number)}`;
const base = loopOf("scene2");
const seed = themeOf(base, "awaiting_merge");
const theme = (lane: string, ...numbers: readonly number[]): Theme => ({
  ...seed,
  lane,
  prs: numbers.map((number) => prWith({ number, url: urlOf(number) })),
});
const one = theme("a", 1);
const two = theme("b", 2);
const boardOfThemes = (...themes: readonly Theme[]): Board =>
  boardWith(loopWith(base, { themes: [...themes], past: [] }));
const board = boardOfThemes(one, two);
const itemOf = (held: Theme): Item => ({ loop: base.key, lane: held.lane });

const listed = (lane: string, number: number, over: Partial<Pulls["pulls"][number]> = {}) =>
  appPullWith({ loop: base.key, lane, number, url: urlOf(number), head: `h${String(number)}`, ...over });
const pullsWith = (pulls: Pulls["pulls"], over: Partial<Pulls> = {}): Pulls => ({
  schema: 2,
  unknown: [],
  canMerge: true,
  merging: null,
  pulls,
  ...over,
});
const both = pullsWith([listed("a", 1), listed("b", 2)]);
const UNSEEN = "PR の最新の中身を読めないので、ここでは Approve もマージもできません。";
const detailed = (number: number, over: Readonly<Record<string, unknown>> = {}) =>
  themePullsWith({
    repo: REPO,
    number,
    url: urlOf(number),
    head: `h${String(number)}`,
    draft: false,
    conflict: "none",
    checks: "passed",
    runs: [],
    approve: { needed: false, state: "none", at: null },
    blocked: "",
    ...over,
  });

/** 返りを手で返す口 */
function held(): { readonly reply: Promise<ChangeResult>; readonly answer: (result: ChangeResult) => void } {
  let answer: (result: ChangeResult) => void = () => undefined;
  const reply = new Promise<ChangeResult>((resolve) => {
    answer = resolve;
  });
  return { reply, answer: (result) => answer(result) };
}

function open(
  over: Readonly<Record<string, unknown>> = {},
  sink = fakeChangeSink(),
  feed: { pulls: Pulls } = { pulls: both },
) {
  const run = liveDone(board, itemOf(one), {
    fetchPulls: () => ({ kind: "ok", pulls: feed.pulls }),
    themePulls: { kind: "ok", pulls: detailed(1, over) },
    changes: sink,
  });
  return { ...run, sink, feed };
}

const named = (name: string): HTMLElement => screen.getByRole("button", { name });
const off = (element: HTMLElement): boolean => element.getAttribute("aria-disabled") === "true";
function must<T>(value: T | null | undefined): T {
  if (value === null || value === undefined) {
    throw new Error("要素が無い");
  }
  return value;
}
const keysOf = <T extends object>(table: T): readonly (keyof T & string)[] =>
  Object.keys(table).filter((key): key is keyof T & string => key in table);
const boxes = (): readonly HTMLInputElement[] => [
  ...document.querySelectorAll<HTMLInputElement>(".lb-done-pick input"),
];
const picking = async (run: ReturnType<typeof liveDone>, ...indexes: readonly number[]): Promise<void> => {
  await waitFor(() => expect(boxes().some((box) => !off(box))).toBe(true));
  for (const index of indexes) {
    await run.user.click(must(boxes()[index]));
  }
};
const dialog = (): HTMLElement => screen.getByRole("alertdialog");
const askedRows = (): readonly string[] =>
  [...document.querySelectorAll(".lb-ask .lb-numbered > li")].map((row) => row.textContent ?? "");

describe("中身の Approve・マージ・draft", () => {
  const cases = [
    ["Approve する", {}, "approve"],
    ["draft を外して Approve する", { draft: true, approve: { needed: true, state: "none", at: null } }, "approve"],
    ["Approve 済み（取り消す）", { approve: { needed: true, state: "approved", at: NOW } }, "withdraw"],
  ] as const;
  for (const [label, over, act] of cases) {
    it(`${label}: 見た PR を送り、送っている間は3つとも押せず、失敗の理由を出して、もう一度押せる`, async () => {
      const wait = held();
      const run = open(over, fakeChangeSink(wait.reply));
      await run.user.click(await screen.findByRole("button", { name: label }));
      expect(run.sink.sent).toEqual([
        { kind: "act", item: itemOf(one), act, pulls: [{ repo: REPO, number: 1, base: "main", head: "h1" }] },
      ]);
      const buttons = [
        ...document.querySelectorAll<HTMLElement>(".lb-pull-foot button"),
        ...document.querySelectorAll<HTMLElement>(".lb-pull-actions button"),
      ];
      expect(buttons.map(off)).toEqual([true, true, true]);
      expect(buttons[0]?.getAttribute("aria-busy")).toBe("true");
      for (const button of buttons) {
        fireEvent.click(button);
      }
      expect(run.sink.sent.length).toBe(1);
      wait.answer("moved");
      await waitFor(() => expect(screen.getByRole("alert").textContent).toContain("開いた後に中身が変わりました"));
      expect(off(named(label))).toBe(false);
      await run.user.click(named(label));
      expect(run.sink.sent.length).toBe(2);
    });
  }

  const Whys: Readonly<Record<ActWhy, string>> = {
    conflict: "main とコンフリクトしているので、マージできません。",
    failed: "検査に落ちているので、マージできません。",
    merging: "ループが main を取り込んでいます。終わるとマージできます。",
    checking: "検査が終わると、マージできます。",
    draft: "draft を外すと、マージできます。",
    unheard: "GitHub に聞けないので、マージできません。",
    unseen: UNSEEN,
    draftUnapproved: "マージするには、draft を外して Approve します。",
    waiting: "マージできるかを、GitHub が確かめています。",
    unread: "検査の結果を GitHub から読めないので、マージできません。GitHub で確かめてください。",
    closed: "マージ済みか、閉じている PR があります。GitHub で確かめてください。",
    queue: "マージキューを使うブランチなので、ここからはマージできません。GitHub でマージしてください。",
    unapproved: "マージするには、中身を見て Approve します。",
    changed: "Approve した後に中身が変わりました。もう一度見て Approve すると、マージできます。",
    inBatch: "マージしています。",
    otherBatch: "ほかの PR をマージしています。終わるとマージできます。",
  };
  const acts = (why: ActWhy): PullActs => ({
    item: itemOf(one),
    pulls: [],
    approve: { act: "approve", undrafts: false, enabled: false },
    draft: { act: "draft", enabled: false },
    merge: {
      row: {
        key: "k",
        target: { item: itemOf(one), pulls: [] },
        title: one.title,
        prs: [],
        unapproved: false,
        unchecked: false,
        intoMain: true,
      },
      enabled: false,
    },
    main: null,
    why,
    sending: null,
    failed: null,
  });
  const drawn = (value: PullActs | "appOnly") => {
    const moves = { onChange: () => undefined, onAsk: () => undefined, onSolve: () => undefined };
    return render(
      <>
        <PullTools acts={value} why="why" onChange={moves.onChange}>
          {null}
        </PullTools>
        <PullFoot acts={value} why="why" solve={null} picking={false} {...moves} />
      </>,
    );
  };
  for (const why of keysOf(Whys)) {
    it(`押せない理由 ${why}: ボタンを消さず、理由の1文をボタンの説明にする`, () => {
      drawn(acts(why));
      const reason = screen.getByText(Whys[why]);
      const buttons = screen.getAllByRole("button");
      expect(buttons.length).toBe(3);
      expect(buttons.map((button) => button.getAttribute("aria-describedby"))).toEqual([
        reason.id,
        reason.id,
        reason.id,
      ]);
    });
  }

  it("ブラウザ版はボタンが0で、理由だけ。一覧のチェックと選ぶ操作も出さない", async () => {
    drawn("appOnly");
    expect(screen.queryAllByRole("button")).toEqual([]);
    expect(screen.getByText("Approve とマージは、Mac アプリの Loop Board でできます。")).toBeDefined();
    cleanup();
    open({}, fakeChangeSink(), { pulls: { ...both, canMerge: false } });
    await screen.findByText("Approve とマージは、Mac アプリの Loop Board でできます。");
    expect(screen.queryByRole("button", { name: /Approve|マージ|draft/ })).toBeNull();
    expect(screen.queryByRole("checkbox")).toBeNull();
    expect(screen.queryByRole("button", { name: "Approve の設定" })).toBeNull();
  });

  it("またがる要求は、マージの前だけ、入れる順の番号を付けて並べる", async () => {
    const spanning = theme("a", 41, 266);
    const numbers = [41, 266];
    const openAs = (ended: boolean): void => {
      const over = ended ? { state: "merged", endedAt: NOW } : { draft: false, conflict: "none", checks: "passed" };
      const detail = themePullsWith(...numbers.map((number) => ({ repo: REPO, number, url: urlOf(number), ...over })));
      const pulls = pullsWith(ended ? [] : numbers.map((number) => listed("a", number)));
      liveDone(boardOfThemes(spanning), itemOf(spanning), {
        pulls: { kind: "ok", pulls },
        themePulls: { kind: "ok", pulls: detail },
      });
    };
    openAs(false);
    const ordered = await screen.findByRole("heading", { name: "リポジトリごとの PR（この順にマージ）" });
    const rows = [...must(ordered.parentElement).querySelectorAll("ol > li")];
    expect(rows.map((row) => /#\d+/.exec(row.textContent ?? "")?.[0])).toEqual(["#41", "#266"]);
    cleanup();
    openAs(true);
    const plain = await screen.findByRole("heading", { name: "リポジトリごとの PR" });
    expect(must(plain.parentElement).querySelector("ol")).toBeNull();
  });

  it("選択の欄が出ている間は、中身のマージを主にしない", async () => {
    const run = open();
    await screen.findByRole("button", { name: "Approve する" });
    expect(named("マージする").className).not.toContain("lb-outline");
    await picking(run, 1);
    expect(named("マージする").className).toContain("lb-outline");
  });
});

const pane = (selector: string): HTMLElement => must(document.querySelector<HTMLElement>(selector));
const namesIn = (selector: string): readonly string[] =>
  [...pane(selector).querySelectorAll("button, a")].map((e) => e.textContent ?? "");
/** 押せる物の説明が指す id は、どれも画面の要素にある */
const dangling = (): readonly string[] =>
  [...document.querySelectorAll(".lb-pull [aria-describedby]")]
    .flatMap((e) => (e.getAttribute("aria-describedby") ?? "").split(" "))
    .filter((id) => document.getElementById(id) === null);

describe("中身の下に固定する欄", () => {
  it("Approve とマージは下の欄に、draft・GitHub・各ステップの入口は題の下に、この順で置く", async () => {
    open();
    await screen.findByRole("button", { name: "Approve する" });
    expect(namesIn(".lb-pull-actions")).toEqual(["draft に戻す", "GitHub", "進捗で各ステップを見る"]);
    expect(namesIn(".lb-pull-foot")).toEqual(["Approve する", "マージする"]);
    expect(pane(".lb-pull").lastElementChild).toBe(pane(".lb-pull-foot"));
  });

  const ended = [
    ["マージ済み", { ...one, state: "merged" as const, endedAt: NOW }],
    ["打ち切り", { ...one, state: "abandoned" as const, endedAt: NOW, abandonedWhy: one.title }],
    ["進行中", { ...themeOf(base, "asking"), lane: "a", prs: one.prs }],
  ] as const;
  for (const [name, held] of ended) {
    it(`${name}の要求には、下の欄を出さない`, async () => {
      liveDone(boardOfThemes(held), itemOf(held), {
        pulls: { kind: "ok", pulls: both },
        themePulls: { kind: "ok", pulls: detailed(1) },
      });
      await waitFor(() => expect(document.querySelector(".lb-pull-body")).not.toBeNull());
      expect(document.querySelector(".lb-pull-foot")).toBeNull();
    });
  }

  const seen = [
    ["マージ待ち", one],
    ["マージ済み", ended[0][1]],
    ["打ち切り", ended[1][1]],
  ] as const;
  for (const [name, held] of seen) {
    it(`${name}の要求は、GitHub と同じ形のボタンから、進捗の引き出しの受け渡しを開ける`, async () => {
      const run = liveDone(boardOfThemes(held), itemOf(held), {
        pulls: { kind: "ok", pulls: both },
        themePulls: { kind: "ok", pulls: detailed(1) },
      });
      const entry = await screen.findByRole("link", { name: "進捗で各ステップを見る" });
      expect(screen.queryByText("たどった道を見る")).toBeNull();
      expect(entry.className).toContain("lb-outline");
      expect(screen.getByRole("link", { name: /^GitHub/ }).className).toContain("lb-outline");
      run.urlHash.change(entry.getAttribute("href") ?? "");
      await waitFor(() => expect(drawerIn(run.container)?.querySelector(".lb-handoff h2")).toBeTruthy());
    });
  }

  it("ブラウザ版は、題の下に1文を出し、下の欄を出さない", async () => {
    open({}, fakeChangeSink(), { pulls: { ...both, canMerge: false } });
    const note = await screen.findByText("Approve とマージは、Mac アプリの Loop Board でできます。");
    expect(note.previousElementSibling).toBe(pane(".lb-pull-actions"));
    expect(document.querySelector(".lb-pull-foot")).toBeNull();
  });

  it("押せない Approve・マージ・draft の説明は、画面にある理由の1文を指す", async () => {
    const wait = held();
    const run = open({ draft: true, blocked: "draft" }, fakeChangeSink(wait.reply), {
      pulls: pullsWith([listed("a", 1, { draft: true, blocked: "draft" })]),
    });
    const reason = await screen.findByText("draft を外すと、マージできます。");
    expect(named("マージする").getAttribute("aria-describedby")).toBe(reason.id);
    expect(pane(".lb-pull-foot").contains(reason)).toBe(true);
    await run.user.click(named("draft を外して Approve する"));
    expect(dangling()).toEqual([]);
  });

  const unasked = (...left: ReturnType<typeof detailed>["pulls"]): PullFetch => ({
    kind: "ok",
    pulls: { ...detailed(1), pulls: left, unknown: [REPO] },
  });
  const nothing = pullsWith([], { unknown: [REPO] });
  for (const [name, pulls, themePulls, merge] of [
    ["中身が届かない", both, { kind: "failed" }, "マージする"],
    ["中身だけ GitHub に聞けない", both, unasked(...detailed(1).pulls), "マージする"],
    ["一覧も中身も GitHub に聞けない", nothing, unasked(), "マージする"],
    ["PR が2本あり、どちらも聞けない", nothing, unasked(), "2本を順にマージする"],
  ] as const) {
    it(`${name}ときは、3つとも押せない理由の1文を下の欄に出し、説明はそれを指す`, async () => {
      const held = merge === "マージする" ? one : theme("a", 1, 2);
      liveDone(boardOfThemes(held), itemOf(held), { pulls: { kind: "ok", pulls }, themePulls });
      const reason = await screen.findByText(UNSEEN);
      expect(pane(".lb-pull-foot").contains(reason)).toBe(true);
      expect(pane(".lb-pull").textContent).toContain("GitHub に聞けません。");
      for (const label of ["Approve する", merge, "draft に戻す"]) {
        expect(off(named(label)), label).toBe(true);
        expect(named(label).getAttribute("aria-describedby"), label).toBe(reason.id);
      }
    });
  }

  it("Approve した後の読みが GitHub まで届かず、配る側の控えも消えていても、読んだ本文を残す", async () => {
    let cut = false;
    const run = liveDone(board, itemOf(one), {
      pulls: { kind: "ok", pulls: both },
      fetchThemePulls: () => (cut ? unasked() : { kind: "ok", pulls: detailed(1, { body: "先に読んだ本文" }) }),
      changes: fakeChangeSink(),
    });
    const approve = await screen.findByRole("button", { name: "Approve する" });
    await screen.findByText("先に読んだ本文");
    cut = true;
    await run.user.click(approve);
    await screen.findByText(UNSEEN);
    expect(pane(".lb-pull-body").textContent).toContain("先に読んだ本文");
    expect(pane(".lb-pull").textContent).toContain("GitHub に聞けません。");
  });

  it("中身を読めない要求も、一覧からは選んでマージできる", async () => {
    const run = liveDone(board, itemOf(one), { pulls: { kind: "ok", pulls: both }, themePulls: { kind: "failed" } });
    await screen.findByText(UNSEEN);
    await picking(run, 0);
    expect(off(named("選んだ1本をマージする"))).toBe(false);
  });

  it("中身を読み込んでいる間は理由の1文が無いので、説明を付けない", async () => {
    liveDone(board, itemOf(one), {
      pulls: { kind: "ok", pulls: both },
      fetchThemePulls: () => new Promise(() => undefined),
    });
    await screen.findByRole("button", { name: "マージする" });
    expect(document.querySelector(".lb-pull-why")).toBeNull();
    expect(off(named("マージする"))).toBe(true);
    expect(off(named("draft に戻す"))).toBe(true);
    expect(dangling()).toEqual([]);
  });

  for (const [name, label] of [
    ["Approve", "Approve する"],
    ["draft", "draft に戻す"],
  ] as const) {
    it(`${name} の失敗は、下の欄に知らせる`, async () => {
      const run = open({}, fakeChangeSink("moved"));
      await run.user.click(await screen.findByRole("button", { name: label }));
      const alert = await screen.findByRole("alert");
      expect(pane(".lb-pull-foot").contains(alert)).toBe(true);
    });
  }

  it("キーボードだけで、題の下から本文のリンク、下の欄の順に動き、Approve とマージを押せる", async () => {
    const run = open({ body: "[資料](https://example.com/notes)" });
    await screen.findByRole("button", { name: "Approve する" });
    const body = await screen.findByRole("link", { name: /資料/ });
    pane(".lb-pull h2").focus();
    const order = [
      named("draft に戻す"),
      screen.getByRole("link", { name: /^GitHub/ }),
      screen.getByRole("link", { name: "進捗で各ステップを見る" }),
      body,
      named("Approve する"),
      named("マージする"),
    ];
    for (const target of order) {
      await run.user.tab();
      expect(document.activeElement).toBe(target);
    }
    await run.user.keyboard("{Enter}");
    await run.user.click(within(dialog()).getByRole("button", { name: "やめる" }));
    named("Approve する").focus();
    await run.user.keyboard("{Enter}");
    expect(run.sink.sent.map((change) => change.kind)).toEqual(["act"]);
  });

  it("まとめて選ぶボタンは、押しても同じ要素のまま字が替わり、焦点が残る", async () => {
    const run = open();
    const every = await screen.findByRole("button", { name: "マージできる2本を選ぶ" });
    every.focus();
    await run.user.keyboard("{Enter}");
    expect(pane(".lb-done-every")).toBe(every);
    expect(every.textContent).toBe("選択を外す");
    expect(document.activeElement).toBe(every);
    await run.user.keyboard("{Enter}");
    expect(boxes().map((box) => box.checked)).toEqual([false, false]);
    expect(document.activeElement).toBe(every);
  });
});

describe("選択と確かめの窓", () => {
  it("キーボードだけで2本を選んで送り、始まったら窓を閉じて、焦点を知らせへ移す", async () => {
    const run = open({}, fakeChangeSink("started"));
    await waitFor(() => expect(boxes().filter((box) => !off(box)).length).toBe(2));
    for (const box of boxes()) {
      box.focus();
      await run.user.keyboard(" ");
    }
    expect(screen.getByText("2本を選択中")).toBeDefined();
    named("選んだ2本をマージする").focus();
    await run.user.keyboard("{Enter}");
    await waitFor(() => expect(document.activeElement).toBe(within(dialog()).getByRole("button", { name: "やめる" })));
    await run.user.tab({ shift: true });
    expect(document.activeElement).toBe(within(dialog()).getByRole("button", { name: "2本をマージする" }));
    run.feed.pulls = pullsWith(both.pulls, {
      merging: { id: 3, phase: "confirming", endedAt: null, items: [] },
    });
    await run.user.keyboard("{Enter}");
    expect(run.sink.sent.map((change) => change.kind)).toEqual(["merge"]);
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    expect(screen.queryByText("2本を選択中")).toBeNull();
    expect(document.activeElement).toBe(document.querySelector(".lb-merge-note"));
  });

  it("1本の字と、2本以上の字", async () => {
    const run = open();
    await picking(run, 0);
    await run.user.click(named("選んだ1本をマージする"));
    expect(within(dialog()).getByRole("heading").textContent).toBe("PR #1 をマージしますか");
    expect(dialog().textContent).toContain("main に入れます。マージした分は、画面からは元に戻せません。");
    expect(within(dialog()).getByRole("button", { name: "マージする" })).toBeDefined();
    await run.user.click(within(dialog()).getByRole("button", { name: "やめる" }));
    await picking(run, 1);
    await run.user.click(named("選んだ2本をマージする"));
    expect(within(dialog()).getByRole("heading").textContent).toBe("2本をまとめてマージしますか");
    expect(dialog().textContent).toContain("上から順に main に入れます。");
  });

  it("main でない取り込み先・Approve なし・検査なし・またがる要求の字", async () => {
    const spanning = theme("s", 41, 266);
    const pulls = pullsWith([listed("s", 41, { base: "develop", checks: "none" }), listed("s", 266)]);
    const run = liveDone(boardOfThemes(spanning), null, { pulls: { kind: "ok", pulls } });
    await run.user.click(await screen.findByRole("button", { name: "マージできる1本を選ぶ" }));
    await run.user.click(named("選んだ1本をマージする"));
    expect(dialog().textContent).toContain("それぞれの取り込み先に入れます。");
    expect(askedRows()[0]).toContain(
      "#41 → #266（この順。先に全部を確かめ、1本でも通らなければどれもマージしません。始めた後に止まったときは、済んだ分は残ります）・Approve なし・検査なし",
    );
  });

  it("開いた後に読み直しが届いても行は替わらず、始められなければ窓に理由を出し、送る間は閉じない", async () => {
    const wait = held();
    const run = open({}, fakeChangeSink(wait.reply));
    await picking(run, 0, 1);
    await run.user.click(named("選んだ2本をマージする"));
    const before = askedRows();
    run.poll(boardOfThemes(one, two, theme("c", 3)));
    await waitFor(() => expect(boxes().length).toBe(3));
    expect(askedRows()).toEqual(before);
    await run.user.click(within(dialog()).getByRole("button", { name: "2本をマージする" }));
    expect(run.sink.sent[0]).toMatchObject({ targets: [{ pulls: [{ head: "h1" }] }, { pulls: [{ head: "h2" }] }] });
    const cancel = within(dialog()).getByRole("button", { name: "やめる" });
    expect(off(cancel)).toBe(true);
    fireEvent.click(cancel);
    await run.user.keyboard("{Escape}");
    fireEvent(dialog(), new Event("cancel", { cancelable: true }));
    expect(screen.getByRole("alertdialog")).toBeDefined();
    run.feed.pulls = pullsWith([
      listed("a", 1, { head: "new" }),
      listed("b", 2, { head: "new", draft: true, blocked: "draft" }),
    ]);
    wait.answer("busy");
    await waitFor(() =>
      expect(within(dialog()).getByRole("alert").textContent).toContain(
        "マージが動いています。終わってから押してください",
      ),
    );
    await waitFor(() => expect(off(must(boxes()[1]))).toBe(true));
    expect(askedRows()).toEqual(before);
    await run.user.click(within(dialog()).getByRole("button", { name: "2本をマージする" }));
    expect(run.sink.sent[1]).toMatchObject({ targets: [{ pulls: [{ head: "h1" }] }, { pulls: [{ head: "h2" }] }] });
    await waitFor(() => expect(off(within(dialog()).getByRole("button", { name: "やめる" }))).toBe(false));
    await run.user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
  });

  it("まとめて選ぶと「選択を外す」に替わり、探して絞ると見えている分の数になる", async () => {
    const run = open();
    await run.user.click(await screen.findByRole("button", { name: "マージできる2本を選ぶ" }));
    expect(boxes().map((box) => box.checked)).toEqual([true, true]);
    const head = document.querySelector<HTMLElement>(".lb-done-every");
    expect(head?.textContent).toBe("選択を外す");
    await run.user.click(must(head));
    expect(boxes().map((box) => box.checked)).toEqual([false, false]);
    await run.user.type(screen.getByRole("searchbox"), "#2");
    expect(named("マージできる1本を選ぶ")).toBeDefined();
    expect(screen.getByRole("checkbox", { name: "#2 を選ぶ" })).toBeDefined();
  });
});

describe("進み具合と結果の知らせ", () => {
  const Lefts: Readonly<Record<Exclude<MergeResult, "" | "merged">, string>> = {
    conflict: "はコンフリクトがあったので、マージしていません。",
    moved: "は開いた後に中身が変わったので、マージしていません。",
    closed: "はマージ済みか閉じていたので、何もしていません。",
    queue: "はマージキューを使うブランチなので、マージしていません。GitHub でマージしてください。",
    draft: "は draft なので、マージしていません。",
    busy: "はループが main を取り込んでいたので、マージしていません。",
    unknown: "はマージできるかを GitHub が確かめ終わらなかったので、マージしていません。",
    checks: "は検査が終わっていないか落ちているので、マージしていません。",
    unapproved: "は Approve が無いので、マージしていません。",
    refused: "はマージ待ちでなくなっていたので、マージしていません。",
    failed: "は GitHub がマージを受け付けませんでした。",
    unsure: "はマージできたかを確かめられません。GitHub で見てください。",
    unsent: "は GitHub につながらないか、前の PR の結果が分からないので、マージしていません。",
    partial: "は一部の PR だけをマージしました。残りを GitHub で見てください。",
    elsewhere: "は見ていたのと違うブランチに入りました。戻すときは、GitHub の「Revert」で戻す PR を作れます。",
  };
  const textOf = (): string => document.querySelector(".lb-merge-note")?.textContent ?? "";
  for (const result of keysOf(Lefts)) {
    it(`残った理由 ${result}`, () => {
      const items = [
        { key: "1", href: "#one", prs: [{ repo: null, number: 41 }] },
        { key: "2", href: "#two", prs: [] },
      ];
      const left = [{ result, items }];
      render(<MergeNote note={{ kind: "done", id: 1, merged: 2, left }} onClose={() => undefined} />);
      expect(textOf()).toContain(`2本をマージしました。#41・この要求${Lefts[result]}`);
      expect(screen.getAllByRole("link").map((link) => link.getAttribute("href"))).toEqual(["#one", "#two"]);
    });
  }

  it("1本も入ったと言えず、確かめられない要求があれば、マージしていないとは言わない", () => {
    const left = [{ result: "unsure" as const, items: [{ key: "1", href: "#one", prs: [] }] }];
    render(<MergeNote note={{ kind: "done", id: 1, merged: 0, left }} onClose={() => undefined} />);
    expect(textOf()).toContain("マージできたと確かめられた PR はありません。");
    expect(textOf()).not.toContain("1本もマージしていません。");
  });

  const running = [
    [{ kind: "confirming", id: 1, total: 3 }, "本人確認を待っています。済むと、3本を順にマージします。"],
    [{ kind: "merging", id: 1, at: 2, total: 3 }, "3本中2本目をマージしています。"],
  ] as const;
  for (const [note, text] of running) {
    it(`${note.kind}: 字を出し、「閉じる」は無い`, () => {
      render(<MergeNote note={note} onClose={() => undefined} />);
      expect(textOf()).toBe(text);
      expect(screen.queryByRole("button")).toBeNull();
    });
  }

  const ended = [
    [{ kind: "canceled", id: 4 }, "本人確認が済まなかったので、1本もマージしていません。"],
    [{ kind: "done", id: 4, merged: 0, left: [] }, "1本もマージしていません。"],
  ] as const;
  for (const [note, text] of ended) {
    it(`${note.kind}: 字と「閉じる」`, () => {
      const closed: number[] = [];
      render(<MergeNote note={note} onClose={(id) => closed.push(id)} />);
      expect(textOf()).toContain(text);
      fireEvent.click(named("閉じる"));
      expect(closed).toEqual([4]);
    });
  }

  it("番号のリンクは、その要求の中身へ行き、「閉じる」で知らせが消えて焦点は残る", async () => {
    const items = [{ loop: base.key, lane: "b", result: "conflict" as const }];
    const merging = { id: 9, phase: "done" as const, endedAt: NOW, items };
    const run = open({}, fakeChangeSink(), { pulls: { ...both, merging } });
    const note = (): HTMLElement => must(document.querySelector<HTMLElement>(".lb-merge-note"));
    const link = await waitFor(() => within(note()).getByRole("link", { name: "#2" }));
    expect(link.getAttribute("href")).toContain(encodeURIComponent("b"));
    expect(link.getAttribute("href")).toContain("view=done");
    await run.user.click(within(note()).getByRole("button", { name: "閉じる" }));
    expect(textOf()).toBe("");
    expect(document.activeElement).toBe(note());
  });
});
