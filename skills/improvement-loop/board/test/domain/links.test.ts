import { describe, expect, it } from "vitest";
import { parseRoute } from "@/domain/route";
import links from "../fixtures/links.json";

describe("通知とメニューバーが開く画面の位置", () => {
  it.each(links)("$kind $loop $lane", ({ loop, lane, kind, hash }) => {
    const route = parseRoute(hash);
    expect(route).toStrictEqual({
      scope: { kind: "loop", key: loop },
      item: kind === "stopped" ? null : { loop, lane },
      ...(kind === "ready" ? { view: "done" } : {}),
    });
    expect(lane === "").toBe(kind === "stopped");
  });
});
