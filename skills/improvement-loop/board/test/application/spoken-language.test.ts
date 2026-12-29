import { afterEach, describe, expect, it, vi } from "vitest";
import { spokenLanguage, spokenNow } from "@/infrastructure/spoken-language";
import { fakePrefs } from "../support/fakes";

/** 開いた環境の偽物。host はアプリの窓が埋める言語の meta */
function open(browser: readonly string[], host: string | null = null): { lang: string } {
  const documentElement = { lang: "en" };
  vi.stubGlobal("document", {
    documentElement,
    querySelector: () => (host === null ? null : { getAttribute: () => host }),
  });
  vi.stubGlobal("navigator", { languages: browser });
  return documentElement;
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("画面の言語の決め方", () => {
  it("保存が無ければ、ブラウザの並びで先に出る日本語か英語。どちらも無ければ英語", () => {
    for (const [browser, shown] of [
      [["fr", "ja-JP", "en-US"], "ja"],
      [["en-GB", "ja"], "en"],
      [["fr-FR"], "en"],
      [[], "en"],
    ] as const) {
      const root = open(browser);
      expect(spokenLanguage(fakePrefs()).current()).toBe(shown);
      expect(root.lang).toBe(shown);
      expect(spokenNow()).toBe(shown);
    }
  });

  it("アプリの窓の言語はブラウザより先で、保存した言語はさらに先", () => {
    open(["en-US"], "ja_JP.UTF-8");
    expect(spokenLanguage(fakePrefs()).current()).toBe("ja");
    const prefs = fakePrefs();
    prefs.writeLanguage("en");
    expect(spokenLanguage(prefs).current()).toBe("en");
  });

  it("切り替えると html の lang と保存が替わり、次に開いても同じ言語", () => {
    const root = open(["ja"]);
    const prefs = fakePrefs();
    const language = spokenLanguage(prefs);
    language.choose("en");
    expect([language.current(), root.lang, spokenNow()]).toEqual(["en", "en", "en"]);
    expect(spokenLanguage(prefs).current()).toBe("en");
  });
});
