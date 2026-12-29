import { InternationalizationProvider } from "@astryxdesign/core/i18n";
import jaJP from "@astryxdesign/core/locales/ja-JP.generated.js";
import type { ReactNode } from "react";

/** 部品の言葉を画面の言語に合わせる。英語は部品が内蔵する */
export function BoardLocale({
  language,
  children,
}: {
  readonly language: "ja" | "en";
  readonly children: ReactNode;
}): ReactNode {
  return (
    <InternationalizationProvider locale={language === "ja" ? "ja-JP" : "en"} messages={{ "ja-JP": jaJP }}>
      {children}
    </InternationalizationProvider>
  );
}
