export const LANGUAGES = ["ja", "en"] as const;

export type Language = (typeof LANGUAGES)[number];

const TAG = /^(ja|en)(?:$|[-_.@])/i;

/** OS とブラウザは地域や字の組を付けて返し、そのまま比べるとどの言語にも当たらない */
export function languageOf(tag: string): Language | null {
  const found = TAG.exec(tag)?.[1]?.toLowerCase();
  return LANGUAGES.find((language) => language === found) ?? null;
}

/** Go の言語の決め方と同じく、前から見て最初の日本語か英語。どちらも無ければ英語 */
export function pickLanguage(tags: readonly string[]): Language {
  return tags.map(languageOf).find((language) => language !== null) ?? "en";
}

export const otherLanguage = (language: Language): Language => (language === "ja" ? "en" : "ja");
