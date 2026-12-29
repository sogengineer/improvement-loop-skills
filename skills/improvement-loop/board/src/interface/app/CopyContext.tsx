import { createContext, type ReactNode, useContext } from "react";
import type { Language } from "@/domain/language";
import { type Copy, copyOf } from "@/interface/copy/ui-copy";

const CopyContext = createContext<Copy>(copyOf("ja"));

/** 画面の言葉の表を配る。大域の値を書き換えると、替えた直後に描き直されず、試験どうしが影響し合う */
export function CopyProvider({
  language,
  children,
}: {
  readonly language: Language;
  readonly children: ReactNode;
}): ReactNode {
  return <CopyContext value={copyOf(language)}>{children}</CopyContext>;
}

export const useCopy = (): Copy => useContext(CopyContext);
