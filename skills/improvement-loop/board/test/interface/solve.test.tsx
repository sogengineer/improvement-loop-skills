import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { ChangeSink } from "@/application/ports/change-sink.port";
import type { Board, Pulls, SendResult } from "@/contract/loop-board.types";
import type { ConflictsFetch } from "@/domain/poll-plan";
import { pullTable } from "@/domain/pulls";
import type { Item } from "@/domain/route";
import { NOTHING_SENT } from "@/domain/sending";
import type { Solving } from "@/domain/solve";
import { type SolveView, solveView } from "@/domain/views/solve.view";
import { SolveDialog } from "@/interface/parts/SolveDialog";
import { boardWith, conflictsOf, NOW, spotWith, themePullsWith, unreadableOf } from "../support/boards";
import { fakeChangeSink, fakePrefs, returnedDetail } from "../support/fakes";
import { liveBoard } from "../support/live-board";
import {
  boardHolding,
  conflicted,
  itemOf,
  loopHolding,
  pullsWith,
  REPO,
  theme,
  turnWith,
  urlOf,
  waiting,
} from "../support/solve";

afterEach(cleanup);

const item = itemOf();
const OPEN = "コンフリクトを解消する";
const TRUST = "ループに解消を任せる";
const GITHUB = "GitHub で自分で直す（新しいタブで開く）";
const stopped = { canResume: true };
const spots: ConflictsFetch = {
  kind: "ok",
  conflicts: conflictsOf([{ files: [spotWith("apps/web/SaveBar.tsx", { theirs: [] })] }]),
};

type Feed = {
  readonly board?: Board;
  readonly pulls?: Pulls;
  readonly reply?: SendResult | Promise<SendResult>;
  readonly answering?: boolean;
  readonly changes?: ChangeSink;
  readonly conflicts?: () => Promise<ConflictsFetch>;
  readonly over?: Readonly<Record<string, unknown>>;
  readonly at?: Item | null;
};

function open(feed: Feed = {}) {
  const reads: number[] = [];
  const shared: { pulls: Pulls } = { pulls: feed.pulls ?? pullsWith([conflicted()]) };
  const detailOf = (over: Readonly<Record<string, unknown>>) =>
    themePullsWith({
      repo: REPO,
      number: 1,
      url: urlOf(1),
      head: "h1",
      draft: false,
      conflict: "found",
      checks: "passed",
      runs: [],
      approve: { needed: false, state: "none", at: null },
      blocked: "conflict",
      ...over,
    });
  const theirs = { detail: detailOf(feed.over ?? {}) };
  const run = liveBoard(
    [feed.board ?? boardHolding()],
    feed.at === undefined ? item : feed.at,
    feed.reply ?? "recorded",
    feed.answering ?? true,
    fakePrefs(),
    { kind: "all" },
    returnedDetail,
    {
      fetchPulls: () => ({ kind: "ok", pulls: shared.pulls }),
      fetchThemePulls: () => ({ kind: "ok", pulls: theirs.detail }),
      changes: feed.changes ?? fakeChangeSink(),
      conflicts: () => {
        reads.push(1);
        return feed.conflicts?.() ?? Promise.resolve(spots);
      },
    },
  );
  const conflictFound = (): void => {
    theirs.detail = detailOf({});
  };
  const conflictSolved = (): void => {
    theirs.detail = detailOf({ conflict: "none", blocked: "" });
  };
  return { ...run, reads, shared, conflictFound, conflictSolved };
}

const window_ = (): HTMLElement => screen.getByRole("alertdialog");
const inside = (name: string): HTMLElement => within(window_()).getByRole("button", { name });
const off = (element: HTMLElement): boolean => element.getAttribute("aria-disabled") === "true";
const closed = (): Promise<void> => waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
const entry = (): Promise<HTMLElement> => screen.findByRole("button", { name: OPEN });
const enter = async (run: ReturnType<typeof open>): Promise<void> => {
  await run.user.click(await entry());
  await waitFor(() => expect(window_().textContent).toContain("SaveBar.tsx"));
};

describe("入口", () => {
  it("アプリでは、理由の欄の中に出し、まだ始まらないうちは一言足す", async () => {
    open();
    const button = await entry();
    const why = button.closest(".lb-pull-why");
    expect(why?.textContent).toContain("main とコンフリクトしているので、マージできません。");
    expect(why?.textContent).toContain("まもなくループが解消に取りかかります。");
    expect(document.querySelectorAll(".lb-pull-why").length).toBe(1);
  });

  it("押せないマージの説明は、下の欄のコンフリクトの字を指す", async () => {
    open();
    const why = (await entry()).closest(".lb-pull-why");
    const merge = await screen.findByRole("button", { name: "マージする" });
    const id = merge.getAttribute("aria-describedby") ?? "";
    expect(why?.contains(document.getElementById(id))).toBe(true);
    expect(why?.closest(".lb-pull-foot")).not.toBeNull();
  });

  it("ループが止まっていれば、一言を足さない", async () => {
    open({ board: boardHolding(stopped) });
    expect((await entry()).closest(".lb-pull-why")?.textContent).not.toContain("まもなく");
  });

  it("ブラウザ版でも下の欄に出し、題の下にアプリでできることを出す", async () => {
    open({ pulls: pullsWith([conflicted(1, { approve: null, blocked: "refused" })], { canMerge: false }) });
    await entry();
    const whys = [...document.querySelectorAll(".lb-pull-why")];
    expect(whys.map((why) => why.getAttribute("data-why"))).toEqual(["appOnly", "conflict"]);
    expect(whys[1]?.querySelector("button")).not.toBeNull();
    expect(document.querySelector(".lb-pull-foot")?.children.length).toBe(1);
  });

  it("まとめてマージの途中の要求には出さない", async () => {
    const merging = {
      id: 1,
      phase: "merging" as const,
      endedAt: null,
      items: [{ loop: item.loop, lane: item.lane, result: "" as const }],
    };
    open({ pulls: pullsWith([conflicted()], { merging }) });
    await screen.findByText("マージしています。");
    expect(screen.queryByRole("button", { name: OPEN })).toBeNull();
  });
});

const base: SolveView = {
  item,
  plan: "soon",
  handed: false,
  until: null,
  late: null,
  after: null,
  base: "main",
  reapprove: false,
  spots: { load: "failed" },
  github: [{ repo: null, number: 1, href: `${urlOf(1)}/conflicts` }],
  main: "trust",
  turnHref: "#turn",
  sending: false,
  failed: null,
};

const WHAT = "同じ所が2つの変更で書き換わっています。マージはまだしていません。";
const HANDED = "ループに任せました。終わると検査を通し、PR を更新します。";
const REAPPROVE = "中身が変わるので、終わったらもう一度 Approve が要ります。";
const ASK = "コンフリクトを解消してください";
const SOLVING = "ループが解消します";

type Words = readonly [string, Partial<SolveView>, string, readonly string[], readonly string[]];

const table: readonly Words[] = [
  ["soon", {}, ASK, [WHAT, "ループは5分おきに main を見に行き、一緒に解消します。"], [TRUST, GITHUB, "やめる"]],
  [
    "soon で10分を過ぎた",
    { late: 25, base: "develop" },
    ASK,
    [
      WHAT,
      "develop が進んでから25分たっても、まだ始まっていません。ほかの作業の空きを待っているか、develop を取れていません。",
    ],
    [TRUST, GITHUB, "やめる"],
  ],
  [
    "resume",
    { plan: "resume", reapprove: true },
    ASK,
    [
      WHAT,
      "ループが止まっています。任せると、ループを再開してから解消します。ほかの要求も続きから進みます。",
      REAPPROVE,
    ],
    [TRUST, GITHUB, "やめる"],
  ],
  [
    "送れない画面の resume",
    { plan: "resume", main: "github" },
    ASK,
    [WHAT, "ループが止まっています。再開するまで、解消は始まりません。"],
    [GITHUB, "閉じる"],
  ],
  [
    "limited",
    { plan: "limited", until: { kind: "today", clock: "14:00" }, main: "close", reapprove: true },
    ASK,
    [WHAT, "使用量の上限で待っています。今日\u00a014:00 に自動で続き、そのときに解消します。", REAPPROVE],
    ["閉じる", GITHUB],
  ],
  [
    "limited で時刻が無い",
    { plan: "limited", main: "close" },
    ASK,
    [WHAT, "使用量の上限で待っています。空くと自動で続き、そのときに解消します。"],
    ["閉じる", GITHUB],
  ],
  [
    "stopping",
    { plan: "stopping", main: "close", reapprove: true },
    ASK,
    [WHAT, "ループを止めている途中です。止まってから、もう一度開いてください。"],
    ["閉じる", GITHUB],
  ],
  [
    "working",
    { plan: "working", main: "close", reapprove: true },
    SOLVING,
    [WHAT, "いま解消しています。終わると検査を通し、PR を更新します。", REAPPROVE],
    ["閉じる", GITHUB],
  ],
  [
    "turn",
    { plan: "turn", main: "turn" },
    ASK,
    [WHAT, "解消の途中で、あなたの対応を待っています。"],
    ["対応する", GITHUB, "閉じる"],
  ],
  [
    "finished",
    { plan: "finished", main: "github" },
    ASK,
    [WHAT, "このループは終わっているので、任せられません。"],
    [GITHUB, "閉じる"],
  ],
  [
    "unreadable",
    { plan: "unreadable", main: "github" },
    ASK,
    [WHAT, "ループの記録を読めないので、任せられません。"],
    [GITHUB, "閉じる"],
  ],
  [
    "cleared で ready",
    { plan: "cleared", after: "ready", main: "close" },
    "コンフリクトはなくなりました",
    ["そのままマージに進めます。"],
    ["閉じる"],
  ],
  [
    "cleared で unapproved",
    { plan: "cleared", after: "unapproved", main: "close" },
    "コンフリクトはなくなりました",
    ["中身が変わったので、もう一度見て Approve すると、マージできます。"],
    ["閉じる"],
  ],
  ["cleared でほか", { plan: "cleared", main: "close" }, "コンフリクトはなくなりました", [], ["閉じる"]],
  ["soon で任せた後", { handed: true, main: "close" }, SOLVING, [WHAT, HANDED], ["閉じる", GITHUB]],
  ["resume で任せた後", { plan: "resume", handed: true, main: "close" }, SOLVING, [WHAT, HANDED], ["閉じる", GITHUB]],
  [
    "working で任せた後",
    { plan: "working", handed: true, main: "close", reapprove: true },
    SOLVING,
    [WHAT, HANDED, REAPPROVE],
    ["閉じる", GITHUB],
  ],
];

const drawn = (over: Partial<SolveView>) =>
  render(<SolveDialog view={{ ...base, ...over }} onClose={() => undefined} onTrust={() => undefined} />);
const buttonsOf = (): readonly string[] =>
  [...window_().querySelectorAll(".lb-confirm-actions > *")].map(
    (element) => element.getAttribute("aria-label") ?? element.textContent ?? "",
  );
const linesOf = (): readonly string[] =>
  [...window_().querySelectorAll(".lb-solve > p:not([role])")].map((line) => line.textContent ?? "");

describe("窓の字", () => {
  for (const [name, over, title, lines, buttons] of table) {
    it(name, () => {
      drawn(over);
      expect(within(window_()).getByRole("heading", { level: 2 }).textContent).toBe(title);
      expect(linesOf()).toEqual(lines);
      expect(buttonsOf()).toEqual(buttons);
      const primary = window_().querySelectorAll('.lb-confirm-actions > [data-variant="primary"]');
      expect(primary.length).toBe(1);
    });
  }

  const lost: readonly (readonly [string, Board, string])[] = [
    [
      "止めている途中",
      boardHolding({ state: "stopping" }),
      "ループを止めている途中です。止まってから、もう一度開いてください。",
    ],
    [
      "対応待ち",
      boardHolding({}, { ...theme, turns: [turnWith("merge")] }),
      "解消の途中で、あなたの対応を待っています。",
    ],
    ["終わった", boardHolding({ state: "finished" }), "このループは終わっているので、任せられません。"],
    ["読めない", boardWith(unreadableOf(loopHolding().key)), "ループの記録を読めないので、任せられません。"],
  ];
  for (const [name, board, note] of lost) {
    it(`${name}では、任せた後でも題と文が「任せました」にならない`, () => {
      const solving: Solving = { item, trust: "waiting", conflicts: { load: "failed" } };
      const view = solveView(board, solving, {
        table: pullTable(pullsWith([conflicted()]), null),
        sending: NOTHING_SENT,
        answering: true,
        scope: { kind: "all" },
        now: NOW,
        offset: 540,
      });
      drawn(view ?? {});
      expect(within(window_()).getByRole("heading", { level: 2 }).textContent).toBe(ASK);
      expect(linesOf()).toEqual([WHAT, note]);
    });
  }

  it("対応するは要求の引き出しへ移り、GitHub は /conflicts を新しいタブで開く", () => {
    drawn({ plan: "turn", main: "turn" });
    expect(within(window_()).getByRole("link", { name: "対応する" }).getAttribute("href")).toBe("#turn");
    const link = within(window_()).getByRole("link", { name: GITHUB });
    expect(link.getAttribute("href")).toBe(`${urlOf(1)}/conflicts`);
    expect(link.getAttribute("target")).toBe("_blank");
  });

  it("2本以上は、リポジトリと番号を付ける", () => {
    drawn({
      github: [
        { repo: "ouchi-app", number: 1, href: "https://example.com/1" },
        { repo: "ouchi-web", number: 2, href: "https://example.com/2" },
      ],
    });
    expect(buttonsOf()).toEqual([
      TRUST,
      "GitHub ouchi-app\u00a0#1（新しいタブで開く）",
      "GitHub ouchi-web\u00a0#2（新しいタブで開く）",
      "やめる",
    ]);
  });

  it("カードは名と両側の題を出し、題の無い側は「—」にする。組の名と残りも出す", () => {
    const groups = [
      { repo: "ouchi-app", number: 1, files: [{ key: "1", name: "a.ts", mine: [], theirs: [] }] },
      { repo: "ouchi-web", number: 2, files: [] },
    ];
    drawn({ spots: { load: "ok", groups, more: 3, documents: 2 }, base: "develop" });
    const card = window_().querySelector(".lb-spot");
    expect(card?.querySelector("h3")?.textContent).toBe("a.ts");
    expect(card?.textContent).toBe("a.tsこの PR—先に develop に入った変更—");
    expect(window_().textContent).toContain("ouchi-web\u00a0#2");
    expect(window_().textContent).toContain("ほか 3ファイル");
    expect(window_().textContent).toContain("文書 2件");
  });

  it("調べている間と、調べられないときの字。無くなった後と対応待ちと読めないときは出さない", () => {
    const text = (over: Partial<SolveView>): string => {
      drawn(over);
      const found = window_().querySelector('.lb-confirm [role="status"]')?.textContent ?? "";
      cleanup();
      return found;
    };
    expect(text({ spots: { load: "reading" } })).toBe("ぶつかった所を調べています");
    expect(text({})).toBe("どこがぶつかったかは、GitHub で見られます。");
    for (const plan of ["cleared", "turn", "unreadable"] as const) {
      expect(text({ plan })).toBe("");
    }
  });

  it("送っている間は読み込み中で、閉じられない", () => {
    const calls: string[] = [];
    render(
      <SolveDialog
        view={{ ...base, plan: "resume", sending: true }}
        onClose={() => calls.push("close")}
        onTrust={() => undefined}
      />,
    );
    expect(inside(TRUST).getAttribute("aria-busy")).toBe("true");
    expect(off(inside("やめる"))).toBe(true);
    fireEvent.click(inside("やめる"));
    fireEvent(window_(), new Event("cancel", { cancelable: true }));
    expect(calls).toEqual([]);
  });
});

describe("任せる", () => {
  it("ループが動いていれば何も送らず、任せた形になる", async () => {
    const run = open();
    await enter(run);
    await run.user.click(inside(TRUST));
    expect(window_().textContent).toContain(HANDED);
    expect(run.answers.sent).toEqual([]);
    expect(within(window_()).queryByRole("button", { name: TRUST })).toBeNull();
    await run.user.click(inside("閉じる"));
    await closed();
  });

  it("止まっていれば再開を1回だけ送り、返りが届くまで閉じられない", async () => {
    let answer: (result: SendResult) => void = () => undefined;
    const reply = new Promise<SendResult>((resolve) => {
      answer = resolve;
    });
    const run = open({ board: boardHolding(stopped), reply });
    await enter(run);
    await run.user.click(inside(TRUST));
    fireEvent.click(inside(TRUST));
    expect(run.answers.sent).toEqual([{ loop: item.loop, request: { kind: "restart" } }]);
    expect(inside(TRUST).getAttribute("aria-busy")).toBe("true");
    await run.user.keyboard("{Escape}");
    fireEvent(window_(), new Event("cancel", { cancelable: true }));
    expect(screen.getByRole("alertdialog")).toBeDefined();
    answer("recorded");
    await waitFor(() => expect(window_().textContent).toContain(HANDED));
    expect(off(inside("閉じる"))).toBe(false);
  });

  it("動いているループで任せた後に止まれば、任せるのボタンが戻り、押すと再開を1回送る", async () => {
    const run = open({ board: boardHolding({ state: "working", canResume: false }) });
    await enter(run);
    await run.user.click(inside(TRUST));
    expect(window_().textContent).toContain(HANDED);
    run.poll(boardHolding(stopped));
    await waitFor(() => expect(inside(TRUST)).toBeDefined());
    expect(window_().textContent).not.toContain(HANDED);
    expect(run.answers.sent).toEqual([]);
    await run.user.click(inside(TRUST));
    expect(run.answers.sent).toEqual([{ loop: item.loop, request: { kind: "restart" } }]);
  });

  it("再開が通らなければ理由を出し、もう一度押せる", async () => {
    const run = open({ board: boardHolding(stopped), reply: "not_started" });
    await enter(run);
    await run.user.click(inside(TRUST));
    await waitFor(() =>
      expect(within(window_()).getByRole("alert").textContent).toContain("ランナーを起こせませんでした"),
    );
    await run.user.click(inside(TRUST));
    await waitFor(() => expect(run.answers.sent.length).toBe(2));
  });

  it("送れない画面では、止まったループに任せるを出さない", async () => {
    const run = open({ board: boardHolding(stopped), answering: false });
    await enter(run);
    expect(within(window_()).queryByRole("button", { name: TRUST })).toBeNull();
    expect(within(window_()).getByRole("link", { name: GITHUB })).toBeDefined();
  });

  it("キーボードだけで開いて任せて閉じると、焦点は窓の中に残り、閉じると押したボタンへ戻る", async () => {
    const run = open();
    const button = await entry();
    button.focus();
    await run.user.keyboard("{Enter}");
    await waitFor(() => expect(document.activeElement).toBe(inside("やめる")));
    await run.user.tab({ shift: true });
    await run.user.tab({ shift: true });
    expect(document.activeElement).toBe(inside(TRUST));
    await run.user.keyboard("{Enter}");
    expect(document.activeElement).toBe(inside("閉じる"));
    await run.user.keyboard("{Enter}");
    await closed();
    expect(document.activeElement).toBe(button);
  });

  it("閉じた後に押したボタンが消えていれば、中身の題へ移す", async () => {
    const busy = (mine: Pulls["pulls"]): Pulls =>
      pullsWith(mine, {
        merging: { id: 7, phase: "merging", endedAt: null, items: [{ loop: item.loop, lane: "other", result: "" }] },
      });
    const run = open({ pulls: busy([conflicted()]) });
    await enter(run);
    run.shared.pulls = busy([conflicted(1, { conflict: "none", blocked: "" })]);
    run.conflictSolved();
    run.poll(boardHolding());
    await waitFor(() => expect(window_().textContent).toContain("コンフリクトはなくなりました"));
    await run.user.click(inside("閉じる"));
    await closed();
    expect(screen.queryByRole("button", { name: OPEN })).toBeNull();
    await waitFor(() => expect(document.activeElement).toBe(document.querySelector(".lb-pull h2")));
  });
});

describe("ぶつかった所の読み", () => {
  it("開くと1回だけ読み、閉じて開き直すともう1回読む", async () => {
    const run = open();
    await enter(run);
    run.poll(boardHolding());
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(run.reads.length).toBe(1);
    await run.user.click(inside("やめる"));
    await closed();
    await enter(run);
    expect(run.reads.length).toBe(2);
  });

  it("読めなければ、GitHub で見られると出し、ボタンは押せる", async () => {
    const run = open({ conflicts: () => Promise.resolve({ kind: "failed" }) });
    await run.user.click(await entry());
    await waitFor(() => expect(window_().textContent).toContain("どこがぶつかったかは、GitHub で見られます。"));
    expect(off(inside(TRUST))).toBe(false);
  });
});

describe("自分から開く", () => {
  const two = boardHolding({}, theme, waiting("b", 2));
  const ready = () => conflicted(1, { conflict: "none", blocked: "" });
  const done = (result: "conflict" | "merged"): Pulls =>
    pullsWith([conflicted()], {
      merging: { id: 3, phase: "done", endedAt: NOW, items: [{ loop: item.loop, lane: item.lane, result }] },
    });
  const merge = async (): Promise<ReturnType<typeof open>> => {
    const run = open({
      board: two,
      pulls: pullsWith([ready()]),
      changes: fakeChangeSink("started"),
      over: { conflict: "none", blocked: "" },
    });
    await run.user.click(await screen.findByRole("button", { name: "マージする" }));
    run.shared.pulls = pullsWith([ready()], {
      merging: {
        id: 3,
        phase: "merging",
        endedAt: null,
        items: [{ loop: item.loop, lane: item.lane, result: "" }],
      },
    });
    await run.user.click(within(window_()).getByRole("button", { name: "マージする" }));
    await closed();
    return run;
  };

  it("1本だけのマージがコンフリクトで終わると開き、閉じても焦点が迷子にならない", async () => {
    const run = await merge();
    run.shared.pulls = done("conflict");
    run.conflictFound();
    run.poll(two);
    await waitFor(() => expect(screen.getByRole("alertdialog")).toBeDefined(), { timeout: 5000 });
    await waitFor(() => expect(document.activeElement).toBe(inside("やめる")));
    await run.user.click(inside("やめる"));
    await closed();
    await waitFor(() => expect(document.activeElement).toBe(screen.getByRole("button", { name: "マージする" })));
  });

  it("中身の読みがまだ古くても、開いた窓は「なくなりました」と言わず、任せられる", async () => {
    const run = await merge();
    run.shared.pulls = done("conflict");
    run.poll(two);
    await waitFor(() => expect(screen.getByRole("alertdialog")).toBeDefined(), { timeout: 5000 });
    expect(within(window_()).getByRole("heading", { level: 2 }).textContent).toBe(ASK);
    expect(off(inside(TRUST))).toBe(false);
  });
});
