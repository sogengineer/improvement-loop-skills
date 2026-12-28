import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { nextPollDelay, POLL_BASE_MS, POLL_MAX_MS } from "@/domain/poll-delay";

describe("nextPollDelay", () => {
  it("間合いは基本と上限の間にあり、失敗の回数に対して減らない（TS2）", () => {
    fc.assert(
      fc.property(fc.integer({ min: -5, max: 1000 }), fc.integer({ min: -5, max: 1000 }), (a, b) => {
        const [lo, hi] = a <= b ? [a, b] : [b, a];
        expect(nextPollDelay(lo)).toBeLessThanOrEqual(nextPollDelay(hi));
        expect(nextPollDelay(lo)).toBeGreaterThanOrEqual(POLL_BASE_MS);
        expect(nextPollDelay(hi)).toBeLessThanOrEqual(POLL_MAX_MS);
      }),
    );
  });

  it("取れている間は基本の間合い", () => {
    expect(nextPollDelay(0)).toBe(POLL_BASE_MS);
    expect(nextPollDelay(100)).toBe(POLL_MAX_MS);
  });
});
