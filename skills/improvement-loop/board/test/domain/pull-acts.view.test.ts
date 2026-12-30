import { describe, expect, it } from "vitest";
import type { MergeBatch, PullDetail, Pulls, Theme, ThemePulls } from "@/contract/loop-board.types";
import { actKey, type Changes } from "@/domain/changes";
import { momentOf } from "@/domain/durations";
import { pullTable } from "@/domain/pulls";
import { itemKey } from "@/domain/sending";
import { pullView } from "@/domain/views/pull.view";
import { approveChange, draftChange, type PullActs } from "@/domain/views/pull-acts.view";
import {
  appPullWith,
  boardWith,
  JST_OFFSET,
  loopOf,
  loopWith,
  NOW,
  openAfter,
  type PullRead,
  prWith,
  themeOf,
  themePullsOf,
} from "../support/boards";

const base = loopOf("scene1");
const item = { loop: base.key, lane: "a" };
const theme = (over: Partial<Theme> = {}): Theme => ({
  ...themeOf(base, "awaiting_merge"),
  lane: "a",
  prs: [prWith()],
  ...over,
});
const [sample] = themePullsOf().pulls;
const approved = { needed: true, state: "approved", at: NOW } as const;
const owed = { needed: true, state: "none", at: null } as const;
const changed = { needed: true, state: "changed", at: NOW } as const;

type Given = {
  readonly theme?: Theme;
  readonly pull?: Partial<PullDetail>;
  readonly more?: readonly Partial<PullDetail>[];
  readonly read?: PullRead;
  readonly listed?: boolean | "part" | null;
  readonly listedOver?: Partial<Pulls["pulls"][number]>;
  readonly canMerge?: boolean;
  readonly merging?: MergeBatch | null;
  readonly changes?: Changes;
  readonly pullsLoad?: "ok" | "failed";
};

const LISTED: Readonly<Record<string, number>> = { true: 2, part: 1, false: 0 };

function view(given: Given = {}) {
  const one = given.theme ?? theme();
  const overs = [given.pull ?? {}, ...(given.more ?? [])];
  const detail: readonly PullDetail[] =
    sample === undefined
      ? []
      : overs.map((over) => ({ ...sample, ...appPullWith(), ...over, title: sample.title, body: sample.body }));
  const data: ThemePulls = { ...themePullsOf(), pulls: [...detail] };
  const open = openAfter(item, data, given.read ?? "heard");
  const pulls: Pulls | null =
    given.listed === null
      ? null
      : {
          schema: 2,
          unknown: [],
          canMerge: given.canMerge ?? true,
          merging: given.merging ?? null,
          pulls: detail
            .slice(0, LISTED[String(given.listed ?? true)])
            .map((pull, i) => appPullWith({ ...pick(pull), ...item, ...(i === 0 ? given.listedOver : {}) })),
        };
  const board = boardWith(loopWith(base, { themes: [one], past: [] }));
  const look = {
    table: pullTable(pulls, open),
    pulls,
    pullsLoad: given.pullsLoad ?? "ok",
    changes: given.changes ?? {},
    now: NOW,
    offset: JST_OFFSET,
  };
  return pullView(board, { kind: "all" }, open, look);
}

const pick = ({ title, body, additions, deletions, runs, ...pull }: PullDetail) => pull;

function acts(given: Given = {}): PullActs {
  const found = view(given)?.acts;
  if (found === undefined || found === null || found === "appOnly") {
    throw new Error(`ボタンが無い: ${String(found)}`);
  }
  return found;
}

const enabled = (given: Given) => {
  const { approve, draft, merge } = acts(given);
  return [approve.enabled, draft.enabled, merge.enabled];
};

const running = (...items: MergeBatch["items"]): MergeBatch => ({ id: 1, phase: "merging", endedAt: null, items });
const mine = running({ ...item, result: "" });
const others = running({ loop: "other", lane: "z", result: "" });
const sending: Changes = { [actKey(item)]: { kind: "sending", act: "approve" } };
const second = { number: 2, url: "https://github.com/example/ouchi-app/pull/2" } as const;
const two = theme({ prs: [prWith(), prWith(second)] });

describe("ボタンを出すか", () => {
  it("マージ待ちでない・番号のある PR が無い・pulls.json が無ければ出さない", () => {
    expect(view({ theme: theme({ state: "running" }) })?.acts).toBeNull();
    expect(view({ theme: theme({ prs: [prWith({ number: null })] }) })?.acts).toBeNull();
    expect(view({ listed: null })?.acts).toBeNull();
  });

  const lacking: readonly (readonly [string, Given])[] = [
    ["一覧に無い", { listed: false }],
    ["PR が2本で、一覧に無い", { theme: two, more: [second], listed: false }],
    ["PR が2本で、一覧に1本だけある", { theme: two, more: [second], listed: "part" }],
  ];
  it.each(lacking)("%s要求でも、中身が届くまで、押せない3つを理由と出す", (_name, given) => {
    for (const [read, why] of [
      ["loading", "waiting"],
      ["failed", "unseen"],
      ["unasked", "unseen"],
    ] as const) {
      const all = { ...given, pull: { approve: approved }, read };
      expect(enabled(all), read).toEqual([false, false, false]);
      expect(acts(all), read).toMatchObject({
        why,
        main: null,
        pulls: [],
        approve: { act: "approve", undrafts: false },
      });
      expect(view(all)?.approve, read).toBeNull();
    }
    expect(enabled({ ...given, read: "heard" })).toEqual([true, true, true]);
  });

  it("届いた中身に PR が足りなければ、押せない3つを理由と出す", () => {
    expect(enabled({ theme: two })).toEqual([false, false, false]);
    expect(acts({ theme: two }).why).toBe("unseen");
  });

  it("様子が無い間の draft のボタンは、記録の draft で決める", () => {
    const kept = theme({ prs: [prWith({ state: "draft" })] });
    expect(acts({ theme: kept, listed: false, read: "failed" })).toMatchObject({
      draft: { act: "ready" },
      approve: { undrafts: true },
    });
    expect(acts({ listed: false, read: "failed" }).draft.act).toBe("draft");
  });

  it("ブラウザ版では、ボタンの代わりに appOnly にし、Approve の行も出さない", () => {
    expect(view({ canMerge: false })).toMatchObject({ acts: "appOnly", approve: null });
  });

  it("送る先頭と、確かめの窓の行を持つ", () => {
    expect(acts()).toMatchObject({
      item,
      pulls: [{ repo: "example/ouchi-app", number: 1, base: "main", head: "0" }],
      merge: { row: { key: itemKey(item) } },
      sending: null,
      failed: null,
    });
  });
});

describe("押すと送る中身", () => {
  const pulls = [{ repo: "example/ouchi-app", number: 1, base: "main", head: "0" }];
  const change = (act: string) => ({ kind: "act", item, act, pulls });

  it("Approve と取り消しは、今のボタンの操作を、見た先頭のコミットへ送る", () => {
    expect(approveChange(acts())).toEqual(change("approve"));
    expect(approveChange(acts({ pull: { approve: approved } }))).toEqual(change("withdraw"));
  });

  it("draft の切り替えは、今の様子の逆を、見た先頭のコミットへ送る", () => {
    expect(draftChange(acts({ pull: { draft: true } }))).toEqual(change("ready"));
    expect(draftChange(acts({ pull: { draft: false } }))).toEqual(change("draft"));
  });
});

describe("押せるか", () => {
  it("中身を読めていて何も無ければ3つとも押せる", () => {
    expect(enabled({})).toEqual([true, true, true]);
  });

  it("読めていない中身では、一覧の口の値で字だけを出し、3つとも押せない", () => {
    for (const read of ["failed", "unasked", "loading"] as const) {
      expect(enabled({ read }), read).toEqual([false, false, false]);
      expect(enabled({ theme: two, more: [second], read }), read).toEqual([false, false, false]);
    }
  });

  it("送っている間は3つとも押せない", () => {
    expect(enabled({ changes: sending })).toEqual([false, false, false]);
    expect(acts({ changes: sending }).sending).toBe("approve");
  });

  it("まとめてマージの組に入っていれば3つとも、別の組が動いている間はマージが押せない", () => {
    expect(enabled({ merging: mine })).toEqual([false, false, false]);
    expect(enabled({ merging: others })).toEqual([true, true, false]);
    expect(enabled({ merging: { ...mine, endedAt: NOW } })).toEqual([true, true, true]);
  });

  it("閉じた PR があれば3つとも押せない", () => {
    expect(enabled({ pull: { state: "closed", blocked: "closed" } })).toEqual([false, false, false]);
  });

  it("コンフリクトなら Approve とマージが押せない。取り消しは押せる", () => {
    const conflict = { conflict: "found", blocked: "conflict" } as const;
    expect(enabled({ pull: { ...conflict, approve: owed } })).toEqual([false, true, false]);
    expect(enabled({ pull: { ...conflict, approve: approved } })).toEqual([true, true, false]);
  });

  it("draft で Approve が要らなければ Approve は押せず、要れば draft を外して Approve する", () => {
    const draft = { draft: true, blocked: "draft" } as const;
    expect(acts({ pull: draft })).toMatchObject({
      approve: { act: "approve", undrafts: true, enabled: false },
      draft: { act: "ready", enabled: true },
    });
    expect(acts({ pull: { ...draft, approve: owed } }).approve).toEqual({
      act: "approve",
      undrafts: true,
      enabled: true,
    });
  });

  it("Approve が効いていれば取り消しにする", () => {
    expect(acts({ pull: { approve: approved } })).toMatchObject({
      approve: { act: "withdraw", undrafts: false, enabled: true },
      draft: { act: "draft" },
    });
  });

  it("配る側が押せないと言えば、マージは押せない", () => {
    expect(enabled({ pull: { approve: owed, blocked: "unapproved" } })).toEqual([true, true, false]);
  });
});

describe("主のボタンと、押せない理由", () => {
  const found = { conflict: "found", blocked: "conflict" } as const;
  it.each<[string, Given, PullActs["why"], PullActs["main"]]>([
    ["組に入っている", { merging: mine }, "inBatch", "merge"],
    ["コンフリクト", { pull: { ...found, approve: owed } }, "conflict", null],
    ["検査に落ちた", { pull: { checks: "failed", blocked: "checks", approve: owed } }, "failed", "approve"],
    [
      "取り込み中",
      { theme: theme({ prs: [prWith({ checks: "merging" })] }), pull: { blocked: "busy" } },
      "merging",
      null,
    ],
    ["検査中", { pull: { checks: "running", blocked: "checks" } }, "checking", null],
    ["draft", { pull: { draft: true, blocked: "draft" } }, "draft", null],
    [
      "draft で Approve が要る",
      { pull: { draft: true, blocked: "draft", approve: owed } },
      "draftUnapproved",
      "approve",
    ],
    ["draft で Approve 済み", { pull: { draft: true, blocked: "draft", approve: approved } }, "draft", null],
    ["GitHub が確かめ中", { pull: { conflict: "unknown", blocked: "unknown" } }, "waiting", null],
    ["検査を読めない", { pull: { checks: "unknown", blocked: "checks" } }, "unread", null],
    ["GitHub に聞けない", { pull: { conflict: "unknown", blocked: "unknown" }, pullsLoad: "failed" }, "unheard", null],
    [
      "聞けず、検査も読めない",
      { pull: { checks: "unknown", conflict: "unknown", blocked: "checks" }, pullsLoad: "failed" },
      "unread",
      null,
    ],
    [
      "閉じた PR があり、もう1つは計算中",
      { pull: { state: "merged", blocked: "closed" }, more: [{ ...second, conflict: "unknown" }], theme: two },
      "closed",
      null,
    ],
    ["閉じた PR がある", { pull: { state: "merged", blocked: "closed" }, more: [second], theme: two }, "closed", null],
    ["マージキューを使う先", { pull: { blocked: "queue" } }, "queue", null],
    ["マージキューを使う先の draft", { pull: { draft: true, blocked: "queue" } }, "queue", null],
    ["Approve が無い", { pull: { approve: owed, blocked: "unapproved" } }, "unapproved", "approve"],
    ["Approve の後に変わった", { pull: { approve: changed, blocked: "unapproved" } }, "changed", "approve"],
    ["ほかの組が動いている", { merging: others }, "otherBatch", "merge"],
    ["中身が届かない", { read: "failed" }, "unseen", "merge"],
    ["中身を GitHub に聞けない", { read: "unasked" }, "unseen", "merge"],
    [
      "中身が届かず、Approve も無い",
      { read: "failed", pull: { approve: owed, blocked: "unapproved" } },
      "unseen",
      "approve",
    ],
    ["中身が届かないコンフリクト", { read: "failed", pull: { ...found, approve: owed } }, "conflict", null],
    ["中身が届かず、組に入っている", { read: "failed", merging: mine }, "inBatch", "merge"],
    ["中身を読み込んでいる", { read: "loading" }, null, "merge"],
    ["押せる", {}, null, "merge"],
  ])("%s", (_name, given, why, main) => {
    expect(acts(given)).toMatchObject({ why, main });
  });

  it("一覧が先に終わりを知った PR があれば、中身が開いたままでも閉じた扱いにして、何も押せない", () => {
    const given: Given = { theme: two, more: [second] };
    const ended = { ...given, listedOver: { state: "merged", blocked: "closed" } } as const;
    expect(acts(given).why).toBeNull();
    expect(acts(ended).why).toBe("closed");
    expect(enabled(ended)).toEqual([false, false, false]);
  });

  it("送っている間も主のボタンは変えない", () => {
    expect(acts({ changes: sending }).main).toBe("merge");
  });

  it("失敗は、同じ操作のボタンがまだあるときだけ出す", () => {
    const failed = (act: "approve" | "withdraw" | "draft" | "ready" | null): Changes => ({
      [actKey(item)]: { kind: "failed", act, result: "moved" },
    });
    expect(acts({ changes: failed("approve") }).failed).toBe("moved");
    expect(acts({ changes: failed("draft") }).failed).toBe("moved");
    for (const gone of ["withdraw", "ready", null] as const) {
      expect(acts({ changes: failed(gone) }).failed).toBeNull();
    }
  });
});

describe("Approve の事実", () => {
  const fact = (given: Given) => view(given)?.approve;

  it("要るのはどれか1つが要れば。1つでも変われば changed、全部効けば approved で、時刻はいちばん後", () => {
    const later = { ...approved, needed: false, at: NOW + 60_000 };
    const pair = (first: PullDetail["approve"], after: PullDetail["approve"]) =>
      fact({ theme: two, pull: { approve: first }, more: [{ ...second, approve: after }] });
    expect(pair(approved, later)).toEqual({
      state: "approved",
      needed: true,
      at: momentOf(NOW + 60_000, NOW, JST_OFFSET),
    });
    expect(pair(approved, owed)).toEqual({ state: "none", needed: true, at: null });
    expect(pair(approved, changed)).toEqual({ state: "changed", needed: true, at: null });
    expect(pair(null, null)).toEqual({ state: "none", needed: false, at: null });
    expect(fact({ pull: { approve: { ...approved, at: null } } })).toEqual({
      state: "approved",
      needed: true,
      at: null,
    });
  });

  it("PR の様子が無ければ出さない。終わった要求では、効いていた物だけを残す", () => {
    expect(fact({ read: "loading", listed: false })).toBeNull();
    for (const state of ["merged", "abandoned"] as const) {
      const ended = theme({ state, endedAt: NOW });
      expect(fact({ theme: ended, pull: { approve: approved } })?.state).toBe("approved");
      expect(fact({ theme: ended, pull: { approve: owed } })).toBeNull();
    }
  });
});
