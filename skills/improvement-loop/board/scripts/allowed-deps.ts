export type AllowedDependency = { readonly name: string; readonly dev: boolean; readonly why: string };

export const ALLOWED_DEPENDENCIES: readonly AllowedDependency[] = [
  { name: "react", dev: false, why: "Astryx が React 19 の部品のため" },
  { name: "react-dom", dev: false, why: "React を描く先" },
  { name: "@astryxdesign/core", dev: false, why: "部品とテーマの仕組み（オーナーの決定）" },
  {
    name: "@astryxdesign/theme-matcha",
    dev: false,
    why: "テーマの値（CSS 変数）と字の形（MIT・字の形は手元の woff2 で外を読まない）。オーナーが抹茶を指定",
  },
  { name: "@stylexjs/stylex", dev: false, why: "@astryxdesign/core の peer。src からは読まない（DP7）" },
  {
    name: "lucide-react",
    dev: false,
    why: "状態・工程のアイコンの形（ISC）。theme-matcha が同じ版を使い、線の太さが揃う。版は theme-matcha が引くのと同じ 1.80.0（2026-11-25 公開で7日を満たす）",
  },
  { name: "zod", dev: false, why: "board.json の形を1か所で確かめる（TY4）" },
  {
    name: "@xyflow/react",
    dev: false,
    why: "路線図（MIT）。Astryx に図の部品が無く（@astryxdesign/charts は非公開）、オーナーが名指しした。読めるのは parts の RouteMap・FlowStage と theme の base.css だけ。版は 13.0.3（2026-11-23 公開で7日を満たす）",
  },
  { name: "@astryxdesign/cli", dev: true, why: "部品の文書を引く。init は走らせない（AX6）" },
  { name: "@biomejs/biome", dev: true, why: "lint・整形" },
  { name: "oxlint", dev: true, why: "型を見る lint" },
  { name: "oxlint-tsgolint", dev: true, why: "oxlint の型の情報" },
  { name: "typescript", dev: true, why: "型の検査" },
  { name: "vite", dev: true, why: "組み立て" },
  { name: "@vitejs/plugin-react", dev: true, why: "JSX の変換" },
  { name: "vitest", dev: true, why: "テスト" },
  { name: "@vitest/coverage-v8", dev: true, why: "純粋な関数を全部通す（TS1）" },
  { name: "fast-check", dev: true, why: "性質テスト（TS2）" },
  { name: "happy-dom", dev: true, why: "部品のテストの DOM" },
  { name: "@testing-library/react", dev: true, why: "部品を描いて問う" },
  { name: "@testing-library/dom", dev: true, why: "@testing-library/react の peer" },
  { name: "@testing-library/user-event", dev: true, why: "キーボードの操作を確かめる（AC2）" },
  { name: "@types/node", dev: true, why: "scripts の型" },
  { name: "@types/react", dev: true, why: "React の型" },
  { name: "@types/react-dom", dev: true, why: "React DOM の型" },
  { name: "json5", dev: true, why: "biome.jsonc を検査の試験で読む" },
];

export const FORBIDDEN_DEPENDENCIES: Readonly<Record<string, string>> = {
  astryx: "npm の astryx は Meta の Astryx と別物（ISC・0.0.0）。@astryxdesign/… の名前で入れる",
  "@astryxdesign/lab": "公開されていない（private）",
  "@astryxdesign/charts": "公開されていない（private）",
};

export const ALLOWED_LICENSES: ReadonlySet<string> = new Set([
  "MIT",
  "ISC",
  "BSD-2-Clause",
  "BSD-3-Clause",
  "Apache-2.0",
  "0BSD",
  "CC0-1.0",
  "BlueOak-1.0.0",
  "Python-2.0",
  "CC-BY-4.0",
  "MIT-0",
  "MIT OR Apache-2.0",
]);

export const LICENSE_EXCEPTION_PREFIXES: Readonly<Record<string, string>> = {
  "lightningcss-": "lightningcss の機械ごとの本体（同じ理由）",
};

export const LICENSE_EXCEPTIONS: Readonly<Record<string, string>> = {
  lightningcss: "MPL-2.0。vite が組み立てで CSS を縮めるのに使い、dist には入らない。改変も再配布もしない",
};
