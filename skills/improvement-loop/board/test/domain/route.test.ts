import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { EMPTY_ROUTE, escapeTarget, formatRoute, parseRoute, type Route, type Scope, sameScope } from "@/domain/route";

const word = fc.oneof(
  fc.string({ minLength: 1, unit: "grapheme" }),
  fc.constantFrom("a/b", "a&b=c", "おうち アプリ", "%", "+", "#x", "round"),
);

const scope: fc.Arbitrary<Scope> = fc.oneof(
  fc.constant<Scope>({ kind: "all" }),
  fc.record({ kind: fc.constant("project" as const), id: word }),
  fc.record({ kind: fc.constant("loop" as const), key: word }),
);

const item = fc.record({ loop: word, lane: word });

const route: fc.Arbitrary<Route> = fc.oneof(
  fc.record({ scope, item: fc.option(item, { nil: null }) }),
  fc.record({ scope, item, at: fc.nat() }),
);

describe("URL の位置", () => {
  it("書いた位置をそのまま読み戻せる", () => {
    fc.assert(
      fc.property(route, (value) => {
        expect(parseRoute(formatRoute(value))).toEqual(value);
      }),
    );
  });

  it("完了の画面は view=done で、書く順は範囲・view・item・in。at は書かず、読まない", () => {
    const done = { scope: { kind: "all" }, item: { loop: "k", lane: "a" }, view: "done" } as const;
    expect(formatRoute({ ...done, at: 2 })).toBe("#view=done&item=a&in=k");
    expect(formatRoute({ scope: { kind: "loop", key: "k" }, item: null, view: "done" })).toBe("#loop=k&view=done");
    expect(parseRoute("#view=done&item=a&in=k&at=2")).toEqual(done);
    expect(parseRoute("#view=list")).not.toHaveProperty("view");
    expect(escapeTarget(done)).toBeNull();
    fc.assert(
      fc.property(scope, fc.option(item, { nil: null }), (on, opened) => {
        const value: Route = { scope: on, item: opened, view: "done" };
        expect(parseRoute(formatRoute(value))).toEqual(value);
      }),
    );
  });

  it("範囲がそのループのときは in を書かない", () => {
    const own = { scope: { kind: "loop", key: "k" }, item: { loop: "k", lane: "round" } } as const;
    expect(formatRoute(own)).toBe("#loop=k&item=round");
    expect(formatRoute({ ...own, item: { loop: "j", lane: "round" } })).toBe("#loop=k&item=round&in=j");
    expect(formatRoute(EMPTY_ROUTE)).toBe("#");
  });

  it("loop と project が両方あれば loop を取る", () => {
    expect(parseRoute("#project=p&repo=r&loop=k").scope).toEqual({ kind: "loop", key: "k" });
    expect(parseRoute("#repo=r").scope).toEqual({ kind: "all" });
  });

  it("前の形の URL の repo は読み飛ばし、プロジェクトの範囲で開く", () => {
    expect(parseRoute("#project=p&repo=r")).toEqual({ scope: { kind: "project", id: "p" }, item: null });
  });

  it("in の無い item は、範囲がループでなければ無い", () => {
    expect(parseRoute("#item=a").item).toBeNull();
    expect(parseRoute("#project=p&item=a").item).toBeNull();
    expect(parseRoute("#loop=k&item=a").item).toEqual({ loop: "k", lane: "a" });
    expect(parseRoute("#in=k").item).toBeNull();
  });

  it("壊れた % の並びと知らない鍵は無いものとする", () => {
    expect(parseRoute("#loop=%E0%A4%A&item=a&in=k&view=list&item=b&=x&flag")).toEqual({
      scope: { kind: "all" },
      item: { loop: "k", lane: "a" },
    });
  });

  it("at は0以上の整数の字だけを受け、item が無ければ捨てる", () => {
    expect(parseRoute("#loop=k&item=a&at=0").at).toBe(0);
    expect(parseRoute("#loop=k&item=a&at=12").at).toBe(12);
    for (const at of ["-1", "1.5", "01", "", "x", "1e3", "99999999999999999999"]) {
      expect(parseRoute(`#loop=k&item=a&at=${at}`), at).not.toHaveProperty("at");
    }
    expect(parseRoute("#loop=k&item=a&at")).not.toHaveProperty("at");
    expect(parseRoute("#loop=k&at=2")).not.toHaveProperty("at");
    expect(formatRoute({ scope: { kind: "all" }, item: { loop: "k", lane: "a" }, at: 2 })).toBe("#item=a&in=k&at=2");
  });

  it("Esc は引き出しを閉じ、開いていなければ動かない", () => {
    const open: Route = { scope: { kind: "all" }, item: { loop: "k", lane: "a" } };
    expect(escapeTarget(open)).toEqual(EMPTY_ROUTE);
    expect(escapeTarget({ ...open, at: 1 })).toStrictEqual(EMPTY_ROUTE);
    expect(escapeTarget(EMPTY_ROUTE)).toBeNull();
  });

  it("範囲の同じさは、種類と指す物を見る", () => {
    const project: Scope = { kind: "project", id: "p" };
    expect(sameScope(project, { ...project })).toBe(true);
    expect(sameScope(project, { ...project, id: "r" })).toBe(false);
    expect(sameScope({ kind: "all" }, project)).toBe(false);
  });
});
