import type { LanguageChoice } from "@/application/ports/language.port";
import type { Prefs } from "@/application/ports/prefs.port";
import { type Language, languageOf, pickLanguage } from "@/domain/language";

const HOST_META = 'meta[name="loop-board-language"]';

let spoken: Language | null = null;

/** 取りに行く口と会話の口の型を変えずに lang を付けるため、今の言語をここに持つ */
export const spokenNow = (): Language | null => spoken;

function speak(language: Language): void {
  spoken = language;
  document.documentElement.lang = language;
}

/** 保存した言語、アプリの窓の meta、ブラウザの言語の順。保存できない窓でも、開いている間は替えられる */
export function spokenLanguage(prefs: Prefs): LanguageChoice {
  const host = document.querySelector(HOST_META)?.getAttribute("content") ?? "";
  let current = prefs.readLanguage() ?? languageOf(host) ?? pickLanguage(navigator.languages);
  speak(current);
  return {
    current: () => current,
    choose: (language) => {
      current = language;
      speak(language);
      prefs.writeLanguage(language);
    },
  };
}
