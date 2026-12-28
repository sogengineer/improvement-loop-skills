import { cleanup, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { boardOf } from "../support/boards";
import { renderBoard } from "../support/render-board";

afterEach(cleanup);

describe("通知の切り替え", () => {
  it("まだ決めていなければボタン、許した後は「通知オン」", () => {
    renderBoard(boardOf("scene1"), { alerts: "default" });
    expect(screen.getByRole("button", { name: "通知を受け取る" })).toBeDefined();
    cleanup();
    renderBoard(boardOf("scene1"), { alerts: "granted" });
    expect(screen.getByText("通知オン")).toBeDefined();
    expect(screen.queryByRole("button", { name: "通知を受け取る" })).toBeNull();
  });

  for (const alerts of ["denied", "unsupported"] as const) {
    it(`${alerts}: 何も出さない`, () => {
      renderBoard(boardOf("scene1"), { alerts });
      expect(screen.queryByText("通知オン")).toBeNull();
      expect(screen.queryByRole("button", { name: "通知を受け取る" })).toBeNull();
    });
  }
});
