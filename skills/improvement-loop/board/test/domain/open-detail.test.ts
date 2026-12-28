import fc from "fast-check";
import { describe, expect, it } from "vitest";
import type { ThemePulls } from "@/contract/loop-board.types";
import { detailKey, openDetail, reopened, withDetail } from "@/domain/open-detail";
import type { DetailFetch, ItemDetail, PullFetch } from "@/domain/poll-plan";
import { detailOf, themePullsOf } from "../support/boards";

const item = { loop: "k", lane: "r1/a" };
const other = { loop: "k", lane: "r1/b" };
const detail = detailOf("asking");
const pulls = themePullsOf();
const arrived = (theme: DetailFetch, pulled: PullFetch | null = null, of = item): ItemDetail => ({
  item: of,
  theme,
  pulls: pulled,
});
const ok = { kind: "ok", detail } as const;
const pullsOk = { kind: "ok", pulls } as const;
const [pull] = pulls.pulls;
const some = (count: number) => (pull === undefined ? [] : Array.from({ length: count }, () => pull));
/** GitHub に聞けなかった答え。配る側の控えにあった PR だけが並ぶ */
const oldPulls = (count: number): ThemePulls => ({ ...pulls, pulls: some(count), unknown: ["example/ouchi-app"] });
const unasked = (count: number): PullFetch => ({ kind: "ok", pulls: oldPulls(count) });
const loading = { load: "loading", data: null } as const;
const opened = openDetail(item, false);
const read = withDetail(opened, arrived(ok));
const done = openDetail(item, true);

describe("開いている要求の中身", () => {
  it("開いた直後は読み込み中。開いていないときと周の対応待ちは持たない", () => {
    expect(opened).toEqual({ item, theme: loading, pulls: null });
    expect(done).toEqual({ item, theme: loading, pulls: loading });
    expect(openDetail(null, false)).toBeNull();
    expect(openDetail({ loop: "k", lane: "round" }, true)).toBeNull();
  });

  it("読めたら入れ替える。完了の画面では PR も入る", () => {
    expect(read).toEqual({ item, theme: { load: "ok", data: detail }, pulls: null });
    expect(withDetail(done, arrived(ok, pullsOk))?.pulls).toEqual({ load: "ok", data: pulls });
  });

  it("聞いていない PR は読み込み中のまま、聞く画面でなくなれば着いても入れない", () => {
    expect(withDetail(done, arrived(ok))?.pulls).toEqual(loading);
    expect(withDetail(opened, arrived(ok, pullsOk))?.pulls).toBeNull();
  });

  it("片方の口だけの返りは、もう片方の中身を前のまま残す", () => {
    const both = withDetail(done, arrived(ok, pullsOk));
    const listedOnly = withDetail(both, { item, theme: null, pulls: { kind: "badShape" } });
    expect(listedOnly?.theme).toEqual({ load: "ok", data: detail });
    expect(listedOnly?.pulls?.load).toBe("badShape");
    expect(withDetail(both, { item, theme: null, pulls: null })).toBe(both);
  });

  it("別の要求の物と、無い物では変えない", () => {
    expect(withDetail(read, arrived({ kind: "badShape" }, null, other))).toBe(read);
    expect(withDetail(read, null)).toBe(read);
    expect(withDetail(null, arrived({ kind: "failed" }))).toBeNull();
  });

  it("通信の失敗は、前の中身を残したまま届かないとする。続けて届かなければ同じ物を返す", () => {
    const lost = withDetail(read, arrived({ kind: "failed" }));
    expect(lost?.theme).toEqual({ load: "failed", data: detail });
    expect(withDetail(lost, arrived({ kind: "failed" }))).toBe(lost);
    expect(withDetail(opened, arrived({ kind: "failed" }))?.theme).toEqual({ load: "failed", data: null });
    const both = withDetail(done, arrived(ok, pullsOk));
    expect(withDetail(both, arrived(ok, { kind: "failed" }))?.pulls).toEqual({ load: "failed", data: pulls });
    expect(withDetail(done, arrived(ok, { kind: "failed" }))?.pulls?.load).toBe("failed");
  });

  it("GitHub まで届かない答えは、通信が届かない回と同じ扱い。配る側の控えが消えていても、前の本文を残す", () => {
    const both = withDetail(done, arrived(ok, pullsOk));
    expect(withDetail(both, arrived(ok, unasked(0)))?.pulls).toEqual({ load: "failed", data: pulls });
    expect(withDetail(both, arrived(ok, unasked(1)))?.pulls).toEqual({ load: "failed", data: oldPulls(1) });
    expect(withDetail(done, arrived(ok, unasked(0)))?.pulls).toEqual({ load: "failed", data: oldPulls(0) });
  });

  const heard = fc.nat(2).map((count) => ({ kind: "ok", pulls: { ...pulls, pulls: some(count) } }) as const);
  const lost = fc.oneof(fc.constant({ kind: "failed" } as const), fc.nat(2).map(unasked));

  it("性質: 返りをどう並べても、届いた回はその中身になり、届かない回に本文は減らない", () => {
    fc.assert(
      fc.property(fc.array(fc.oneof(heard, lost), { maxLength: 6 }), (list) => {
        let state = done;
        for (const fetched of list) {
          const before = state?.pulls?.data?.pulls.length ?? 0;
          state = withDetail(state, { item, theme: null, pulls: fetched });
          if (fetched.kind === "ok" && fetched.pulls.unknown.length === 0) {
            expect(state?.pulls).toEqual({ load: "ok", data: fetched.pulls });
          } else {
            expect(state?.pulls?.load).toBe("failed");
            expect(state?.pulls?.data?.pulls.length ?? 0).toBeGreaterThanOrEqual(before);
          }
        }
      }),
    );
  });

  it("版か形が違えば、前の中身を捨てる", () => {
    for (const kind of ["newerSchema", "badShape"] as const) {
      expect(withDetail(read, arrived({ kind }))?.theme).toEqual({ load: kind, data: null });
      const both = withDetail(done, arrived(ok, pullsOk));
      expect(withDetail(both, arrived(ok, { kind }))?.pulls).toEqual({ load: kind, data: null });
    }
  });
});

describe("開き直し", () => {
  it("要求と画面が同じなら、前の物をそのまま返す", () => {
    expect(reopened(read, item, false)).toBe(read);
    expect(reopened(null, null, false)).toBeNull();
    expect(reopened(read, null, false)).toBeNull();
  });

  it("画面だけが替われば、読めた中身は持ち越し、鍵は替わる", () => {
    const moved = reopened(read, item, true);
    expect(moved).toEqual({ item, theme: { load: "ok", data: detail }, pulls: loading });
    expect(detailKey(moved)).not.toBe(detailKey(read));
    expect(reopened(moved, item, false)?.pulls).toBeNull();
    expect(detailKey(null)).toBeNull();
  });

  it("要求が替われば捨てる", () => {
    expect(reopened(read, other, false)).toEqual({ item: other, theme: loading, pulls: null });
    expect(reopened(null, item, false)).toEqual(opened);
  });
});
