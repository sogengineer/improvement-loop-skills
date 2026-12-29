import { afterEach, describe, expect, it, vi } from "vitest";
import { EMPTY_DRAFT } from "@/domain/steering";
import { httpBoardSource, httpTalkSink } from "@/infrastructure/http-board-source";
import { spokenLanguage } from "@/infrastructure/spoken-language";
import { fakePrefs } from "../support/fakes";

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("サーバーへ画面の言語を伝える", () => {
  it("board・theme・conflict・talk に今の言語を付け、切り替えた後は替わる", async () => {
    const urls: string[] = [];
    vi.stubGlobal("fetch", (url: string) => {
      urls.push(url);
      return Promise.reject(new Error("x"));
    });
    vi.stubGlobal("document", { documentElement: {}, querySelector: () => ({ getAttribute: () => "token" }) });
    vi.stubGlobal("navigator", { languages: ["ja"] });
    const language = spokenLanguage(fakePrefs());
    const item = { loop: "a", lane: "r1" };
    const askAll = async (): Promise<void> => {
      await httpBoardSource.fetchBoard();
      await httpBoardSource.fetchTheme(item);
      await httpBoardSource.fetchConflicts(item);
      await httpTalkSink.talk({ item, talk: [], draft: EMPTY_DRAFT }).reply;
    };
    await askAll();
    expect(urls).toHaveLength(4);
    expect(urls.every((url) => url.endsWith("lang=ja"))).toBe(true);
    language.choose("en");
    urls.length = 0;
    await askAll();
    expect(urls.every((url) => url.endsWith("lang=en"))).toBe(true);
  });
});
