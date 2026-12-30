import type { Language } from "@/domain/language";
import { JA } from "@/interface/copy/ui-labels";
import { EN } from "@/interface/copy/ui-labels-en";

/** 新設: 日本語の表の字の型を広げる。字の値まで型にすると、英語の表が入らない（流用しない） */
type Widen<T> = T extends string
  ? string
  : T extends (...args: infer A) => infer R
    ? (...args: A) => Widen<R>
    : { readonly [K in keyof T]: Widen<T[K]> };

export type Copy = Widen<typeof JA>;

export const copyOf = (language: Language): Copy => (language === "ja" ? JA : EN);
