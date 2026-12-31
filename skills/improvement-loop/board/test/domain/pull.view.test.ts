import fc from "fast-check";
import { describe, expect, it } from "vitest";
import type { Board, PullDetail, Pulls, Theme, ThemePulls } from "@/contract/loop-board.types";
import { NO_MAKE } from "@/domain/make";
import { type OpenDetail, openDetail, withDetail } from "@/domain/open-detail";
import type { PullFetch } from "@/domain/poll-plan";
import { pullTable, shownBoard } from "@/domain/pulls";
import type { Scope } from "@/domain/route";
import { NO_VIDEO } from "@/domain/video";
import { doneView } from "@/domain/views/done.view";
import { type PullLook, pullView } from "@/domain/views/pull.view";
import {
  boardWith,
  detailOf,
  JST_OFFSET,
  loopOf,
  loopWith,
  NOW,
  openAfter,
  prWith,
  pullsOf,
  pullWith,
  themeOf,
  themePullsOf,
  themePullsWith,
  unreadableOf,
} from "../support/boards";

const all: Scope = { kind: "all" };
const base = loopOf("scene1");
const seed = themeOf(base, "awaiting_merge");
const item = { loop: base.key, lane: "a" };
const theme = (over: Partial<Theme>): Theme => ({ ...seed, lane: "a", prs: [prWith()], ...over });
const boardOfTheme = (one: Theme): Board => boardWith(loopWith(base, { themes: [one], past: [] }));
const look: PullLook = {
  table: new Map(),
  pulls: null,
  pullsLoad: "ok",
  changes: {},
  now: NOW,
  offset: JST_OFFSET,
};
const pulls = themePullsOf();
const [sample] = pulls.pulls;
const detailed = (...over: readonly Partial<PullDetail>[]): ThemePulls => ({
  ...pulls,
  pulls: sample === undefined ? [] : over.map((o) => ({ ...sample, ...o })),
});
const opened = (data: ThemePulls | null): OpenDetail => ({
  item,
  theme: { load: "loading", data: null },
  pulls: data === null ? { load: "failed", data: null } : { load: "ok", data },
});
const view = (
  one: Theme,
  open: OpenDetail | null = opened(detailed({ number: 1 })),
  given: PullLook = { ...look, table: pullTable(null, open) },
) => pullView(boardOfTheme(one), all, open, given);
const facts = (data: ThemePulls) => {
  const found = view(theme({}), opened(data))?.pulls;
  return found?.kind === "ok" ? found.facts : undefined;
};

describe("右の詳しい中身", () => {
  it("開く物が無い・ループや要求が見つからないときは無い", () => {
    expect(view(theme({}), null)).toBeNull();
    expect(view(theme({ lane: "other" }))).toBeNull();
    expect(pullView(boardWith(unreadableOf(base.key)), all, opened(null), look)).toBeNull();
    expect(pullView(boardWith(), all, opened(null), look)).toBeNull();
  });

  it("題・場所・戻る先と進捗の引き出し・記録の PR のリンクを持つ。前の周の要求も出る", () => {
    const old = boardWith(loopWith(base, { themes: [], past: [theme({ state: "merged", endedAt: NOW })] }));
    const found = pullView(old, all, opened(null), look);
    expect(found).toMatchObject({
      title: seed.title,
      place: { project: base.project.name },
      list: "#view=done",
      progress: `#item=a&in=${base.key}`,
      state: "merged",
      ended: { at: { kind: "today" }, why: null },
      links: [{ repo: null, number: 1 }],
      pulls: { kind: "waiting", load: "failed" },
    });
  });

  it("打ち切りは理由を持ち、時刻が無ければ無い。進んでいる要求は going", () => {
    const why = seed.title;
    expect(view(theme({ state: "abandoned", abandonedWhy: why, endedAt: null }))?.ended).toEqual({ at: null, why });
    expect(view(theme({ state: "running" }))).toMatchObject({ state: "going", ended: null });
  });

  it("様子は詳しい口の PR で決め、まだ無ければ一覧の口の値を使う", () => {
    const listed: Pulls = {
      schema: 2,
      canMerge: false,
      merging: null,
      unknown: [],
      pulls: [pullWith({ ...item, checks: "running" })],
    };
    const stateWith = (open: OpenDetail) => view(theme({}), open, { ...look, table: pullTable(listed, open) })?.state;
    expect(stateWith(opened(detailed({ number: 1, conflict: "found" })))).toBe("conflict");
    expect(stateWith(opened(null))).toBe("checking");
    expect(stateWith(opened(detailed()))).toBe("checking");
    expect(view(theme({}), opened(detailed()), look)?.state).toBe("asking");
  });

  it("一覧の口が開いたままでも、詳しい口がマージ済み・閉じたと返せば、終わった様子にする", () => {
    const listed: Pulls = { schema: 2, canMerge: false, merging: null, unknown: [], pulls: [pullWith(item)] };
    for (const [state, expected] of [
      ["merged", "merged"],
      ["closed", "abandoned"],
    ] as const) {
      const open = opened(detailed({ number: 1, state, endedAt: NOW }));
      const board = shownBoard(boardOfTheme(theme({})), {}, listed, open);
      const found = pullView(board, all, open, { ...look, table: pullTable(listed, open) });
      expect(found?.state).toBe(expected);
      const [section] = doneView(board, all, {
        pulls: listed,
        pullsLoad: "ok",
        query: "",
        filter: "all",
        unfolded: [],
        open,
        now: NOW,
        offset: JST_OFFSET,
        picked: [],
        closedNote: null,
      }).sections;
      expect(section).toMatchObject({ rows: [{ state: expected }] });
    }
  });

  it("番号のある PR より届いた PR が少なければ、合計を出さない", () => {
    const two = theme({ prs: [prWith(), prWith({ number: 2 }), prWith({ number: null })] });
    const partial = view(two, opened(detailed({ number: 1 })))?.pulls;
    expect(partial).toMatchObject({ kind: "ok", facts: null, items: [{ number: 1 }] });
    const whole = view(two, opened(detailed({ number: 1 }, { number: 2 })))?.pulls;
    expect(whole).toMatchObject({ facts: { repos: 1 } });
  });

  const Checks = ["passed", "failed", "running", "none", "unknown"] as const;
  const seen = fc.record({
    checks: fc.constantFrom(...Checks),
    conflict: fc.constantFrom("none" as const, "found" as const, "unknown" as const),
    draft: fc.boolean(),
  });
  const runs = fc.array(fc.record({ name: fc.constant("n"), state: fc.constantFrom("passed", "failed", "running") }));

  const reads = fc.constantFrom("heard", "failed", "unasked");

  /** 表が使う側。一覧だけがコンフリクトを知っている回と、中身が GitHub まで届かない回は一覧。一覧にも無ければ分からない */
  const toldBy = <T extends { readonly checks: string; readonly conflict: string }>(
    listed: T | null,
    detail: T,
    heard: boolean,
  ): Pick<T, "checks" | "conflict"> | { readonly checks: "unknown"; readonly conflict: "unknown" } => {
    if (!heard) {
      return listed ?? { checks: "unknown", conflict: "unknown" };
    }
    return listed?.conflict === "found" && detail.conflict !== "found" ? listed : detail;
  };

  it("性質: 一覧・中身・検査の名が食い違っても、検査の欄は様子と同じ値で決まる", () => {
    fc.assert(
      fc.property(seen, seen, runs, reads, fc.boolean(), (listed, detail, named, read, inList) => {
        const one = pullWith({ ...item, ...listed });
        const open = openAfter(item, themePullsWith({ number: 1, url: one.url, ...detail, runs: named }), read);
        const pulls = inList ? [one] : [];
        const table = pullTable({ schema: 2, unknown: [], canMerge: false, merging: null, pulls }, open);
        const found = view(theme({}), open, { ...look, table });
        const kind = found?.pulls.kind === "ok" ? found.pulls.facts?.checks.kind : undefined;
        const told = toldBy(inList ? listed : null, detail, read === "heard");
        expect(found?.pulls).toMatchObject({ kind: "ok", unknown: read !== "heard" });
        expect(kind).toBe(told.checks);
        expect(found?.state === "conflict").toBe(told.conflict === "found");
        if (found?.state === "ready") {
          expect(["passed", "none"]).toContain(kind);
        }
        if (kind === "failed") {
          expect(["failed", "conflict"]).toContain(found?.state);
        }
      }),
    );
  });

  it("理由は theme.json の why。読むまでは読み込みの様子", () => {
    const detail = detailOf("asking");
    expect(view(theme({}))?.why).toEqual({ kind: "waiting", load: "loading" });
    const read = { ...opened(null), theme: { load: "ok", data: detail } } as const;
    expect(view(theme({}), read)?.why).toEqual({ kind: "ok", items: detail.why });
  });

  it("進捗で開いた中身は PR を持たないので、読み込み中にする", () => {
    expect(view(theme({}), openDetail(item, false))?.pulls).toEqual({ kind: "waiting", load: "loading" });
  });

  it("PR の題と本文を出し、聞けないリポジトリがあれば知らせ、PR が無ければ事実も無い", () => {
    const found = view(theme({}))?.pulls;
    expect(found).toMatchObject({ kind: "ok", unknown: false, items: [{ repo: "ouchi-app", number: 1 }] });
    const none: PullFetch = { kind: "ok", pulls: { ...pulls, pulls: [], unknown: ["example/ouchi-app"] } };
    const empty = view(theme({}), withDetail(openDetail(item, true), { item, theme: null, pulls: none }))?.pulls;
    expect(empty).toEqual({ kind: "ok", unknown: true, facts: null, items: [] });
  });

  it("PR をまたいで足し、時刻は一番早い物", () => {
    const two = detailed(
      { repo: "example/ouchi-app", files: 7, additions: 100, deletions: 20, openedAt: NOW },
      { repo: "example/web", files: 4, additions: 20, deletions: 10, openedAt: NOW - 86_400_000 },
    );
    expect(facts(two)).toMatchObject({
      repos: 2,
      files: 11,
      additions: 120,
      deletions: 30,
      opened: { kind: "yesterday" },
    });
  });

  it("検査は、落ちた PR があれば落ちた検査の名、次に検査中、聞けない、合格、無し", () => {
    const run = (state: "passed" | "failed" | "running") => ({ name: seed.title, state });
    const failed = facts(detailed({ checks: "failed", runs: [run("passed"), run("failed"), run("running")] }))?.checks;
    expect(failed).toEqual({ kind: "failed", names: [seed.title] });
    expect(facts(detailed({ runs: [], checks: "failed" }))?.checks).toEqual({ kind: "failed", names: [] });
    const urgent = ["failed", "running", "unknown", "passed", "none"] as const;
    urgent.forEach((checks, at) => {
      for (const other of urgent.slice(at)) {
        const both = detailed({ url: "a", checks: other, runs: [] }, { url: "b", checks, runs: [] });
        expect(facts(both)?.checks.kind, `${checks}・${other}`).toBe(checks);
      }
    });
  });
});

describe("中身の解説動画の欄", () => {
  const listed = (canMerge: boolean): Pulls => ({ schema: 2, unknown: [], canMerge, merging: null, pulls: [] });
  const found = (canMerge: boolean, open = opened(detailed({ number: 1 }))) =>
    view(theme({ state: "merged", endedAt: NOW }), open, {
      ...look,
      table: pullTable(null, open),
      pulls: listed(canMerge),
    })?.video;

  it("前の周のマージ済みにも出し、ブラウザ版は案内だけにし、本文を聞けるまで欄は出さない", () => {
    expect(found(true)).toMatchObject({ kind: "panel", number: 1 });
    expect(found(false)).toEqual({ kind: "appOnly" });
    expect(found(true, opened(null))).toBeNull();
    expect(view(theme({}))?.video).toBeNull();
  });
});

describe("解説動画を作る欄", () => {
  it("作る側の状態を渡したときだけ、様子が届くと出る", () => {
    const data: NonNullable<PullLook["make"]>["data"] = {
      schema: 2,
      status: "idle",
      made: null,
      next: null,
      last: null,
      voices: { engine: "", voices: [] },
    };
    const open = opened(detailed({ number: 1 }));
    const given = { ...look, pulls: { ...pullsOf(), canMerge: false } };
    expect(view(theme({}), open, given)?.make).toBeNull();
    const make = { ...NO_MAKE, data };
    expect(view(theme({}), open, { ...given, make, video: NO_VIDEO })?.make?.acts).toEqual(["ask", "customize"]);
    expect(view(theme({}), opened(null), { ...given, make })?.make).toBeNull();
    expect(view(theme({}), open, { ...look, make })?.make).toBeNull();
  });
});
