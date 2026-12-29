import { createContext, type ReactNode, useContext } from "react";
import type { Language } from "@/domain/language";
import { type Copy, copyOf } from "@/interface/copy/ui-copy";

const CopyContext = createContext<Copy>(copyOf("ja"));

/** 新設: 窓の中の切り替えが受ける値。窓は後ろの画面を操作できなくする（流用しない） */
type Spoken = { readonly language: Language; readonly onChoose: (language: Language) => void };

const SpokenContext = createContext<Spoken>({ language: "ja", onChoose: () => undefined });

/** 画面の言葉の表を配る。大域の値を書き換えると、替えた直後に描き直されず、試験どうしが影響し合う */
export function CopyProvider({ language, onChoose, children }: Spoken & { readonly children: ReactNode }): ReactNode {
  return (
    <SpokenContext value={{ language, onChoose }}>
      <CopyContext value={copyOf(language)}>{children}</CopyContext>
    </SpokenContext>
  );
}

export const useCopy = (): Copy => useContext(CopyContext);
export const useSpoken = (): Spoken => useContext(SpokenContext);
