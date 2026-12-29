import { describe, expect, it } from "vitest";
import { type Language, languageOf, otherLanguage, pickLanguage } from "@/domain/language";

const TAGS: readonly (readonly [string, Language | null])[] = [
  ["ja", "ja"],
  ["ja-JP", "ja"],
  ["ja_JP.UTF-8", "ja"],
  ["JA_jp", "ja"],
  ["ja.UTF-8", "ja"],
  ["en", "en"],
  ["en-US", "en"],
  ["en_GB.UTF-8", "en"],
  ["en@x", "en"],
  ["", null],
  ["C", null],
  ["C.UTF-8", null],
  ["POSIX", null],
  ["jav", null],
  ["jam", null],
  ["eng", null],
  ["fr_FR.UTF-8", null],
  ["zh-Hans-JP", null],
];

describe("言語の決め方", () => {
  it.each(TAGS)("%s は %s と読む", (tag, language) => {
    expect(languageOf(tag)).toBe(language);
  });

  it("前から見て最初の日本語か英語、どちらも無ければ英語", () => {
    expect(pickLanguage(["fr-FR", "ja-JP", "en-US"])).toBe("ja");
    expect(pickLanguage(["de", "en-GB", "ja"])).toBe("en");
    expect(pickLanguage(["fr-FR"])).toBe("en");
    expect(pickLanguage(["jam"])).toBe("en");
    expect(pickLanguage([])).toBe("en");
  });

  it("もう一方の言語", () => {
    expect([otherLanguage("ja"), otherLanguage("en")]).toEqual(["en", "ja"]);
  });
});
