import "@astryxdesign/core/reset.css";
import "@astryxdesign/core/astryx.css";
import "@astryxdesign/theme-matcha/theme.css";
import "@xyflow/react/dist/base.css";
import "./fonts.css";
import "./board-tokens.css";
import "./theme-overrides.css";
import "./board.css";
import "./drawer.css";
import "./shell.css";
import "./kanban.css";
import "./done.css";
import "./merge.css";
import "./solve.css";
import "./steer.css";
import "./talk.css";
import "./status-mark.css";
import "./spin-light.css";
import "./route-map.css";
import { InternationalizationProvider } from "@astryxdesign/core/i18n";
import jaJP from "@astryxdesign/core/locales/ja-JP.generated.js";
import { Theme } from "@astryxdesign/core/theme";
import { matchaTheme } from "@astryxdesign/theme-matcha/built";
import type { ReactNode } from "react";

/** テーマと日本語の言葉の表の読み込みはここ1か所。明暗は利用者の設定に合わせる */
export function BoardTheme({ children }: { readonly children: ReactNode }): ReactNode {
  return (
    <InternationalizationProvider locale="ja-JP" messages={{ "ja-JP": jaJP }}>
      <Theme theme={matchaTheme} mode="system">
        {children}
      </Theme>
    </InternationalizationProvider>
  );
}
