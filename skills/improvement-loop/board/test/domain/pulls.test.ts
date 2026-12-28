import fc from "fast-check";
import { describe, expect, it } from "vitest";
import type { Board, Pull, Pulls, Theme } from "@/contract/loop-board.types";
import { type OpenDetail, openDetail, withDetail } from "@/domain/open-detail";
import { askedOf, type PullState, pullState, pullTable, settled, shownBoard } from "@/domain/pulls";
import { itemKey } from "@/domain/sending";
import {
  boardWith,
  loopOf,
  loopWith,
  prWith,
  pullsOf,
  pullWith,
  themeOf,
  themePullsWith,
  unreadableOf,
} from "../support/boards";

const loop = loopOf("scene1");
const seed = themeOf(loop, "awaiting_merge");
const theme = (over: Partial<Theme>): Theme => ({ ...seed, lane: "a", endedAt: null, ...over });
const boardOfTheme = (one: Theme): Board => boardWith(loopWith(loop, { themes: [one] }), unreadableOf("u"));
const settledTheme = (one: Theme, ...pulls: readonly Pull[]): Theme | undefined => {
  const table = new Map([[itemKey({ loop: loop.key, lane: one.lane }), pulls]]);
  const [first] = settled(boardOfTheme(one), table).loops;
  return first?.kind === "read" ? first.themes[0] : undefined;
};

const STATES: readonly Theme["state"][] = [
  "merged",
  "abandoned",
  "escalated",
  "asking",
  "awaiting_merge",
  "received",
  "paused",
  "running",
  "rescheduled",
  "waiting",
];

describe("PR の表", () => {
  it("要求ごとにまとめる。無ければ空", () => {
    expect(pullTable(null, null).size).toBe(0);
    const table = pullTable(pullsOf(), null);
    expect([...table.values()].map((p) => p.length)).toEqual([1, 1, 1, 1]);
    const [first] = pullsOf().pulls;
    const twice = first === undefined ? [] : [first, { ...first, number: 9 }];
    expect(
      [...pullTable({ schema: 2, canMerge: false, merging: null, unknown: [], pulls: twice }, null).values()][0],
    ).toHaveLength(2);
  });

  it("開いている要求の中身が最後に GitHub まで届かなければ、残してある古い中身でなく一覧の値を使う", () => {
    const item = { loop: "k", lane: "a" };
    const pulls = themePullsWith({ number: 1, conflict: "none" });
    const read = withDetail(openDetail(item, true), { item, theme: null, pulls: { kind: "ok", pulls } });
    const lost = withDetail(read, { item, theme: null, pulls: { kind: "failed" } });
    const old = { ...pulls, unknown: ["example/ouchi-app"] };
    const unasked = withDetail(read, { item, theme: null, pulls: { kind: "ok", pulls: old } });
    const listed = {
      schema: 2 as const,
      canMerge: false,
      merging: null,
      unknown: [],
      pulls: [pullWith({ conflict: "unknown" })],
    };
    const conflictsWith = (open: OpenDetail | null) =>
      pullTable(listed, open)
        .get(itemKey(item))
        ?.map((pull) => pull.conflict);
    expect(conflictsWith(read)).toEqual(["none"]);
    expect(conflictsWith(lost)).toEqual(["unknown"]);
    expect(conflictsWith(unasked)).toEqual(["unknown"]);
    expect(lost?.pulls?.data).toEqual(pulls);
  });
});

describe("一覧と中身の片方だけが新しいとき", () => {
  const item = { loop: "k", lane: "a" };
  const pull = pullWith();
  const tableWith = (listed: Partial<Pull>, detail: Partial<Pull>) => {
    const pulls = themePullsWith({ number: 1, url: pull.url, ...detail });
    const open = withDetail(openDetail(item, true), { item, theme: null, pulls: { kind: "ok", pulls } });
    const list = { schema: 2 as const, unknown: [], canMerge: false, merging: null, pulls: [pullWith(listed)] };
    return pullTable(list, open).get(itemKey(item));
  };
  const statesWith = (listed: Partial<Pull>, detail: Partial<Pull>) =>
    tableWith(listed, detail)?.map((found) => found.state);

  it("どちらかが終わりを知っていれば、終わった様子を使う。別の PR の終わりには引かれない", () => {
    for (const ended of ["merged", "closed"] as const) {
      expect(statesWith({ state: ended }, { state: "open" })).toEqual([ended]);
      expect(statesWith({ state: "open" }, { state: ended })).toEqual([ended]);
    }
    expect(statesWith({ state: "closed" }, { state: "merged" })).toEqual(["merged"]);
    expect(statesWith({ state: "merged", url: `${pull.url}0` }, { state: "open" })).toEqual(["open"]);
  });

  it("どちらかがコンフリクトを知っていれば、もう片方の古い値で「マージできます」と言わない", () => {
    const [found, none] = [
      { conflict: "found", blocked: "conflict" },
      { conflict: "none", blocked: "" },
    ] as const;
    const shown = (listed: Partial<Pull>, detail: Partial<Pull>) =>
      tableWith(listed, detail)?.map(({ conflict, blocked }) => ({ conflict, blocked }));
    expect(shown(found, none)).toEqual([found]);
    expect(shown(none, found)).toEqual([found]);
    expect(shown(none, none)).toEqual([none]);
    expect(shown({ ...found, url: `${pull.url}0` }, none)).toEqual([none]);
    expect(tableWith({ ...found, head: "listed" }, { ...found, head: "read" })?.map(({ head }) => head)).toEqual([
      "read",
    ]);
  });
});

describe("記録より先に終わらせる", () => {
  const one = theme({ prs: [prWith()] });
  const two = theme({ prs: [prWith(), prWith({ number: 2 })] });

  it("番号のある PR が全部終わっていれば、全部マージで merged、1つでも close で abandoned。時刻は遅い方", () => {
    const merged = pullWith({ state: "merged", endedAt: 5 });
    const later = pullWith({ number: 2, state: "merged", endedAt: 9 });
    const closed = pullWith({ number: 2, state: "closed", endedAt: null });
    expect(settledTheme(one, merged)).toMatchObject({ state: "merged", endedAt: 5 });
    expect(settledTheme(two, merged, later)).toMatchObject({ state: "merged", endedAt: 9 });
    expect(settledTheme(two, merged, closed)).toMatchObject({ state: "abandoned", endedAt: 5 });
    expect(settledTheme(one, pullWith({ state: "closed" }))).toMatchObject({ state: "abandoned", endedAt: null });
  });

  it("開いている PR・聞けていない PR があれば変えない。番号のある PR が無ければ変えない", () => {
    expect(settledTheme(one, pullWith())).toBe(one);
    expect(settledTheme(two, pullWith({ state: "merged" }))).toBe(two);
    expect(settledTheme(one)).toBe(one);
    const none = theme({ prs: [prWith({ number: null })] });
    expect(settledTheme(none, pullWith({ state: "merged" }))).toBe(none);
  });

  it("マージ待ちでない要求は変えず、変わらなければ同じ板を返す", () => {
    const board = boardOfTheme(one);
    expect(settled(board, new Map())).toBe(board);
    expect(shownBoard(board, {}, null, null)).toBe(board);
    for (const state of STATES.filter((s) => s !== "awaiting_merge")) {
      const other = theme({ state, prs: [prWith()] });
      expect(settledTheme(other, pullWith({ state: "merged" })), state).toBe(other);
    }
  });

  const urlOf = (repo: number, number: number) => `https://github.com/example/r${String(repo)}/pull/${String(number)}`;
  const themes = fc.record({
    state: fc.constantFrom(...STATES),
    prs: fc.uniqueArray(fc.record({ repo: fc.nat(2), number: fc.integer({ min: 1, max: 4 }) }), {
      maxLength: 3,
      selector: (pr) => urlOf(pr.repo, pr.number),
    }),
  });
  const pulls = fc.array(
    fc.record({
      repo: fc.nat(2),
      number: fc.integer({ min: 1, max: 4 }),
      state: fc.constantFrom("open", "merged", "closed"),
      endedAt: fc.option(fc.nat(), { nil: null }),
    }),
    { maxLength: 4 },
  );

  it("性質: 終わった要求は変わらない・2回当てても同じ・終わっていない PR があれば変わらない", () => {
    fc.assert(
      fc.property(themes, pulls, ({ state, prs }, found) => {
        const given = theme({
          state,
          prs: prs.map((pr) => prWith({ number: pr.number, url: urlOf(pr.repo, pr.number) })),
        });
        const answers = found.map(({ repo, ...p }) => pullWith({ ...p, url: urlOf(repo, p.number) }));
        const once = settledTheme(given, ...answers) ?? given;
        expect(settledTheme(once, ...answers)).toBe(once);
        const unfinished = prs.some((pr) => {
          const shared = prs.filter((other) => other.number === pr.number).length > 1;
          const url = urlOf(pr.repo, pr.number);
          const mine = answers.find((p) => p.number === pr.number && (!shared || p.url === url));
          return mine === undefined || mine.state === "open";
        });
        if (state !== "awaiting_merge" || unfinished) {
          expect(once).toBe(given);
        }
      }),
    );
  });

  const server = "https://github.com/example/server/pull/1";
  const app = "https://github.com/example/app/pull/1";
  const twins = theme({ prs: [prWith({ url: server }), prWith({ url: app })] });

  it("同じ番号の PR が別のリポジトリに2つあれば、URL も合わせて照らす", () => {
    const merged = pullWith({ url: server, state: "merged" });
    expect(settledTheme(twins, merged, pullWith({ url: app }))).toBe(twins);
    expect(settledTheme(twins, merged, pullWith({ url: app, state: "merged" }))).toMatchObject({ state: "merged" });
    expect(pullState(twins, [merged, pullWith({ url: app })])).toBe("waiting");
    expect(pullState(twins, [pullWith({ url: server }), pullWith({ url: app, checks: "failed" })])).toBe("failed");
  });

  it("番号が重ならなければ、URL が違っても番号で照らす（名前の変わったリポジトリ）", () => {
    const renamed = pullWith({ url: app, state: "merged" });
    expect(settledTheme(one, renamed)).toMatchObject({ state: "merged" });
  });
});

describe("PR の今の様子", () => {
  const stateOf = (pr: Partial<Theme["prs"][number]>, pull: Partial<Pull> | null): PullState =>
    pullState(theme({ prs: [prWith(pr)] }), pull === null ? [] : [pullWith(pull)]);

  it.each<[string, Partial<Theme["prs"][number]>, Partial<Pull> | null, PullState]>([
    ["コンフリクト", { checks: "failed" }, { conflict: "found" }, "conflict"],
    ["GitHub の検査が落ちた", { checks: "merging" }, { checks: "failed" }, "failed"],
    ["記録の検査が落ちた", { checks: "failed" }, null, "failed"],
    ["取り込み中", { checks: "merging" }, { checks: "running" }, "merging"],
    ["検査中", {}, { checks: "running", draft: true }, "checking"],
    ["GitHub の draft", {}, { draft: true, conflict: "unknown" }, "draft"],
    ["聞けていない draft", { state: "draft" }, null, "draft"],
    ["聞けていれば記録の draft は見ない", { state: "draft" }, {}, "ready"],
    ["まだ届いていない", {}, null, "asking"],
    ["コンフリクトを計算中", {}, { conflict: "unknown" }, "asking"],
    ["ランナーが取り込んでいる間は、コンフリクトより先", {}, { conflict: "found", blocked: "busy" }, "merging"],
    ["終わった PR は、取り込み中の印より先", {}, { state: "merged", blocked: "busy" }, "waiting"],
    ["検査が無い", {}, { checks: "none" }, "ready"],
    ["GitHub で終わった PR は待ち", { checks: "failed" }, { state: "merged", conflict: "found" }, "waiting"],
    ["GitHub で閉じた PR は待ち", {}, { state: "closed" }, "waiting"],
    ["検査の欄だけ返らない", {}, { checks: "unknown" }, "unheard"],
  ])("%s", (_name, pr, pull, expected) => {
    expect(stateOf(pr, pull)).toBe(expected);
  });

  it("記録で終わった要求はその様子。PR が無ければ待ち", () => {
    expect(pullState(theme({ state: "merged" }), [pullWith({ conflict: "found" })])).toBe("merged");
    expect(pullState(theme({ state: "abandoned" }), [])).toBe("abandoned");
    expect(pullState(theme({ prs: [] }), [])).toBe("waiting");
  });

  it("PR が2つなら、表の上の方", () => {
    const two = theme({ prs: [prWith(), prWith({ number: 2 })] });
    const found = (first: Partial<Pull>, second: Partial<Pull>) =>
      pullState(two, [pullWith(first), pullWith({ number: 2, ...second })]);
    expect(found({}, { conflict: "found" })).toBe("conflict");
    expect(found({ checks: "running" }, { draft: true })).toBe("checking");
    expect(found({}, {})).toBe("ready");
  });
});

describe("GitHub に聞けたか", () => {
  const pulls: Pulls = { schema: 2, canMerge: false, merging: null, pulls: [], unknown: ["example/lost"] };

  it("1度も返事が無い間は yet。読みの失敗・unknown・GitHub の無いリポジトリは failed", () => {
    expect(askedOf({ pulls: null, pullsLoad: "loading" }, "local:/tmp/repo")).toBe("yet");
    expect(askedOf({ pulls, pullsLoad: "ok" }, "example/app")).toBe("heard");
    expect(askedOf({ pulls, pullsLoad: "failed" }, "example/app")).toBe("failed");
    expect(askedOf({ pulls: null, pullsLoad: "badShape" }, "example/app")).toBe("failed");
    expect(askedOf({ pulls, pullsLoad: "ok" }, "example/lost")).toBe("failed");
    expect(askedOf({ pulls, pullsLoad: "ok" }, "local:/tmp/repo")).toBe("failed");
  });

  const stateOf = (pr: Partial<Theme["prs"][number]>, pull: Partial<Pull> | null, asked: "yet" | "failed") =>
    pullState(theme({ prs: [prWith(pr)] }), pull === null ? [] : [pullWith(pull)], asked);

  it.each<[string, Partial<Theme["prs"][number]>, Partial<Pull> | null, PullState, PullState]>([
    ["PR がまだ無い", {}, null, "asking", "unheard"],
    ["コンフリクトを計算中", {}, { conflict: "unknown" }, "asking", "unheard"],
    ["検査の欄だけ返らない", {}, { checks: "unknown" }, "unheard", "unheard"],
    ["番号の無い PR", { number: null }, null, "waiting", "waiting"],
    ["ready", {}, { blocked: "" }, "ready", "ready"],
    ["コンフリクト", {}, { conflict: "found" }, "conflict", "conflict"],
    ["検査に落ちた", { checks: "failed" }, null, "failed", "failed"],
    ["draft", { state: "draft" }, null, "draft", "draft"],
  ])("%s: 返事の前と、聞けないとき", (_name, pr, pull, yet, failed) => {
    expect(stateOf(pr, pull, "yet")).toBe(yet);
    expect(stateOf(pr, pull, "failed")).toBe(failed);
  });

  it("分からない PR があれば、マージ待ちや Approve 待ちより先に出す", () => {
    const two = theme({ prs: [prWith(), prWith({ number: 2 })] });
    const found = [pullWith({ approve: { needed: true, state: "none", at: null } })];
    expect(pullState(two, found, "failed")).toBe("unheard");
    expect(pullState(two, found, "yet")).toBe("asking");
  });
});
