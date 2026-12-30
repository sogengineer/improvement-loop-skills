import { describe, expect, it } from "vitest";
import { dayOf, formatClock, momentOf, spanOf, tenThousands } from "@/domain/durations";
import { isOffline, OFFLINE_AFTER_MS, pullsDue } from "@/domain/poll-delay";
import { failuresAfter } from "@/domain/poll-plan";
import { loopTitle } from "@/domain/views/loop-title.view";
import { loopOf, loopWith, unreadableOf } from "../support/boards";

describe("時刻と長さ", () => {
  it("時刻は受けた時差で時と分にする", () => {
    const at = Date.parse("2026-12-22T00:12:59Z");
    expect(formatClock(at, 540)).toBe("09:12");
    expect(formatClock(at, 0)).toBe("00:12");
  });

  it("1時間未満は分、それより長ければ丸めた時間", () => {
    expect(spanOf(26)).toEqual({ unit: "minutes", count: 26 });
    expect(spanOf(-1)).toEqual({ unit: "minutes", count: 0 });
    expect(spanOf(59)).toEqual({ unit: "minutes", count: 59 });
    expect(spanOf(60)).toEqual({ unit: "hours", count: 1 });
    expect(spanOf(2580)).toEqual({ unit: "hours", count: 43 });
  });

  it("日付は受けた時差で月と日にする", () => {
    const at = Date.parse("2026-12-26T23:25:00Z");
    expect(dayOf(at, 540)).toEqual({ year: 2026, month: 12, day: 27 });
    expect(dayOf(at, 0)).toEqual({ year: 2026, month: 12, day: 26 });
  });

  it("出来事の日時は、時差で日を切って今日・昨日・今年の日付・前の年に分ける", () => {
    const now = Date.parse("2026-12-27T03:00:00Z");
    const at = (iso: string) => momentOf(Date.parse(iso), now, 540);
    expect(at("2026-12-26T15:00:00Z")).toEqual({ kind: "today", clock: "00:00" });
    expect(at("2026-12-26T14:59:00Z")).toEqual({ kind: "yesterday", clock: "23:59" });
    expect(at("2026-12-25T14:59:00Z")).toEqual({
      kind: "date",
      day: { year: 2026, month: 12, day: 25 },
      clock: "23:59",
    });
    expect(at("2025-12-31T15:00:00Z")).toEqual({ kind: "date", day: { year: 2026, month: 1, day: 1 }, clock: "00:00" });
    expect(at("2025-12-31T14:59:00Z")).toEqual({
      kind: "older",
      day: { year: 2025, month: 12, day: 31 },
      clock: "23:59",
    });
  });

  it("PR の様子は、完了では20秒、進捗では60秒。完了へ移った回はすぐ読む", () => {
    expect(pullsDue(null, 0, undefined)).toBe(true);
    expect([19_999, 20_000].map((now) => pullsDue({ at: 0, view: "done" }, now, "done"))).toEqual([false, true]);
    expect([59_999, 60_000].map((now) => pullsDue({ at: 0, view: undefined }, now, undefined))).toEqual([false, true]);
    expect(pullsDue({ at: 0, view: undefined }, 1, "done")).toBe(true);
    expect(pullsDue({ at: 0, view: "done" }, 20_000, undefined)).toBe(false);
  });

  it("トークンは1万の単位", () => {
    expect(tenThousands(3_761_000)).toBe(376);
  });

  it("まだ一度も取れていなければ、更新が止まったとは言わない", () => {
    expect(isOffline(null, OFFLINE_AFTER_MS * 10)).toBe(false);
    expect(isOffline(0, OFFLINE_AFTER_MS)).toBe(false);
    expect(isOffline(0, OFFLINE_AFTER_MS + 1)).toBe(true);
  });
});

describe("間合い", () => {
  it("通信の失敗だけを数え、取れたら 0 に戻す", () => {
    expect(failuresAfter(2, { fetched: { kind: "failed" }, detail: null })).toBe(3);
    expect(failuresAfter(2, { fetched: { kind: "badShape" }, detail: null })).toBe(0);
  });
});

describe("ループの呼び方", () => {
  const loop = loopOf("scene1");
  const at = Date.parse("2026-12-26T23:25:00Z");

  it("名があれば名、無ければ始めた時刻。記録が空か読めないときは別の種類", () => {
    expect(loopTitle(loop, 540)).toEqual({ kind: "named", name: loop.name });
    const bare = loopWith(loop, { name: null, startedAt: at });
    expect(loopTitle(bare, 540)).toEqual({ kind: "started", day: { year: 2026, month: 12, day: 27 }, clock: "08:25" });
    expect(loopTitle(loopWith(bare, { startedAt: null }), 540)).toEqual({ kind: "notStarted" });
    expect(loopTitle(unreadableOf("u", { name: null }), 540)).toEqual({ kind: "untitled" });
  });
});
