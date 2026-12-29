import type { Language } from "@/domain/language";

/** 新設: 画面の言語を持つ口（流用しない: Prefs は保存だけで、ブラウザの言語も保存できない窓の今の値も持てない） */
export type LanguageChoice = {
  readonly current: () => Language;
  readonly choose: (language: Language) => void;
};
