import { vi } from "vitest";

vi.stubGlobal("fetch", () => {
  throw new Error("テストは本物の通信をしない（AS6）。口（BoardSource）の偽物を渡す");
});
