import { execFileSync } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";
import { CSS_COLOR_NAMES } from "./css-colors.ts";

export type StyleViolation = { kind: StyleKind; line: number; text: string };
export type StyleKind =
  | "cssOutsideTheme"
  | "colorLiteral"
  | "lengthLiteral"
  | "typographyLiteral"
  | "unknownVariable"
  | "ownTokenNotDerived"
  | "astryxInternals"
  | "keyframesOutsideLight"
  | "motionOutsideLight"
  | "lightWithoutReducedMotion"
  | "statusColorOutsideMark"
  | "variableOverride"
  | "japaneseInCss"
  | "lightSelectorNotAllowed"
  | "motionNotOnLight"
  | "flowTokenNotDerived"
  | "unknownFlowVariable"
  | "flowSelectorOutsideFlow"
  | "overrideBlockNotAllowed"
  | "fontOverrideMissing"
  | "themeFontsImported";

const THEME_DIR = "src/interface/theme/";
const OWN_TOKENS = `${THEME_DIR}board-tokens.css`;
const SPIN_LIGHT = `${THEME_DIR}spin-light.css`;
const STATUS_MARK = `${THEME_DIR}status-mark.css`;
const ROUTE_MAP = `${THEME_DIR}route-map.css`;
const THEME_OVERRIDES = `${THEME_DIR}theme-overrides.css`;
const FONT_FACES = `${THEME_DIR}fonts.css`;
const JA_GOTHIC =
  '"Hiragino Sans", "Hiragino Kaku Gothic ProN", "Yu Gothic UI", "Yu Gothic", "Meiryo", "Noto Sans JP", system-ui, sans-serif';
const PALETTE: readonly (readonly [string, string])[] = [
  ["--color-background-surface", "light-dark(#ffffff, #1a1a1a)"],
  ["--color-background-body", "light-dark(#fafafa, #121212)"],
  ["--color-background-card", "light-dark(#ffffff, #1c1c1c)"],
  ["--color-background-muted", "light-dark(#f3f3f3, #242424)"],
  ["--color-background-popover", "light-dark(#ffffff, #1f1f1f)"],
  ["--color-border", "light-dark(#e6e6e6, #303030)"],
  ["--color-border-emphasized", "light-dark(#c4c4c4, #575757)"],
  ["--color-text-primary", "light-dark(#1d1d1d, #ececec)"],
  ["--color-text-secondary", "light-dark(#616161, #a8a8a8)"],
  ["--color-text-disabled", "light-dark(#8e8e8e, #838383)"],
  ["--color-icon-primary", "light-dark(#1d1d1d, #ececec)"],
  ["--color-icon-secondary", "light-dark(#767676, #949494)"],
  ["--color-overlay", "light-dark(#00000073, #000000a6)"],
  ["--color-overlay-hover", "light-dark(#0000000a, #ffffff0d)"],
  ["--color-overlay-pressed", "light-dark(#00000014, #ffffff1a)"],
  ["--color-neutral", "light-dark(#0000000d, #ffffff14)"],
  ["--color-skeleton", "light-dark(#e6e6e6, #303030)"],
];
const ASTRYX_CSS = ["@astryxdesign/core/astryx.css", "@astryxdesign/theme-matcha/theme.css"];
const FLOW_CSS = "@xyflow/react/dist/base.css";

const OVERRIDABLE: ReadonlySet<string> = new Set([
  "--text-heading-1-leading",
  "--text-heading-2-leading",
  "--text-heading-3-leading",
  "--font-family-heading",
  "--font-family-body",
  "--_button-radius",
  ...PALETTE.map(([name]) => name),
]);
const OVERRIDE_BLOCKS: ReadonlyMap<string, ReadonlyMap<string, string>> = new Map([
  [
    "[data-astryx-theme]",
    new Map([
      ["--text-heading-1-leading", "1.3"],
      ["--text-heading-2-leading", "1.3"],
      ["--text-heading-3-leading", "1.3"],
      ["--font-family-heading", JA_GOTHIC],
      ["--font-family-body", JA_GOTHIC],
      ...PALETTE,
    ]),
  ],
  [
    "[data-astryx-theme] .astryx-button",
    new Map([
      ["border-radius", "var(--board-radius)"],
      ["--_button-radius", "var(--board-radius)"],
    ]),
  ],
]);
const OVERRIDE_SELECTOR = /^\s*\[data-astryx-theme\]\s+\.astryx-button\s*\{\s*$/;
const OWN_SHAPES: ReadonlySet<string> = new Set(["--board-light-reach", "--board-tail", "--board-head"]);
const OWN_SHAPE_VALUE = /^-?\d+(?:\.\d+)?%?$/;
const OWN_DERIVED_VALUE = /^(?:var\(--[\w-]+\)|calc\(var\(--[\w-]+\) \* \d+\))$/;

const COLOR_FUNCTION = /#[0-9a-fA-F]{3,8}\b|\b(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch|color|color-mix|light-dark)\(/i;
const COLOR_PROPERTY =
  /^\s*(?:color|background(?:-color|-image)?|border(?:-[a-z]+)*|outline(?:-color)?|fill|stroke|box-shadow|text-shadow|text-decoration(?:-color)?|caret-color|accent-color|stop-color|flood-color)\s*:(.*)$/i;
const COLOR_NAME = new RegExp(`(?:^|[\\s,(])(?:${CSS_COLOR_NAMES.join("|")})(?=[\\s,;)]|$)`, "i");
const DECLARATION_VALUE = /^\s*[a-z-]+\s*:(.*)$/i;
const CUSTOM_PROPERTY_DEFINITION = /(?:^|[{;])\s*(--[\w-]+)\s*:\s*([^;}]*)/g;
const JAPANESE_STRING = /(["'])(?:(?!\1).)*[\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Han}ー々〆](?:(?!\1).)*\1/u;
const LIGHT_SELECTORS: ReadonlySet<string> = new Set([
  ".lb-light",
  ".lb-light[data-light]",
  ".lb-light[data-light]:has(:focus-visible)",
  ".lb-light[data-light]::before",
  ".lb-light[data-light] > *",
  ".lb-light-block",
  "@keyframes lb-spin",
  "to",
  "@media (prefers-reduced-motion: reduce)",
]);
const LIGHT_ANIMATED: ReadonlySet<string> = new Set([".lb-light[data-light]::before"]);
const MOTION_PROPERTY = /^\s*(?:-[a-z]+-)?(?:animation(?:-[a-z]+)*|transition(?:-[a-z]+)*)\s*:/i;

/** var() の中身を除いた値に、色の関数・16進・色の名前（大文字小文字を問わない）があれば色の直書き */
function hasColorLiteral(line: string): boolean {
  if (COLOR_FUNCTION.test(line)) {
    return true;
  }
  const value = COLOR_PROPERTY.exec(line)?.[1] ?? DECLARATION_VALUE.exec(line)?.[1];
  return value !== undefined && COLOR_NAME.test(value.replace(/var\([^)]*\)/g, " "));
}
const LENGTH_LITERAL = /(?<![\w-])\d*\.?\d+(?:px|rem|em|pt|ch|ex)\b/;
const TYPOGRAPHY =
  /^\s*(?:font-size|font-weight|font-family|line-height|letter-spacing)\s*:(?!\s*var\(--[\w-]+\)\s*;?\s*$)/;
const ASTRYX_INTERNALS = /\[class|\.astryx|\.x[a-z0-9]{5,}\b/;
const STATUS_VAR = /var\(--color-(?:[a-z]+-)?(?:success|warning|error|info)\b/;
const VAR_USE = /var\((--[\w-]+)/g;
const FLOW_HOOK = /var\((--xy-[\w-]+)[,)]/g;
const FLOW_DERIVED = /^var\(--[\w-]+\)$/;
const FLOW_SELECTOR = /\.react-flow|\.lb-flow/;
const VAR_DEF = /(--[\w-]+)\s*:/g;
const MEDIA_CONDITION = /@(?:media|container)\b[^{]*/g;

function definedVariables(cssTexts: readonly string[]): Set<string> {
  return new Set(cssTexts.flatMap((t) => [...t.matchAll(VAR_DEF)].map((m) => m[1] ?? "")));
}

/** 変数の綴りの誤りは描いても気づきにくいため、Astryx の配る CSS に実在するかで止める */
function astryxVariables(): Set<string> {
  const require = createRequire(import.meta.url);
  return definedVariables(ASTRYX_CSS.map((spec) => readFileSync(require.resolve(spec), "utf8")));
}

/** React Flow が外から受ける変数（base.css が var() で読む --xy- の名前）。-default は既定の値の置き場なので外す */
function flowHooks(): Set<string> {
  const require = createRequire(import.meta.url);
  const text = readFileSync(require.resolve(FLOW_CSS), "utf8");
  return new Set([...text.matchAll(FLOW_HOOK)].map((m) => m[1] ?? "").filter((n) => !n.endsWith("-default")));
}

/** 変数の定義を行のどこにあっても全部見る。--xy- は route-map.css だけで、受ける名前に変数1つを結ぶ */
function definitionChecks(path: string, line: string, hooks: ReadonlySet<string>): StyleKind[] {
  return [...line.matchAll(CUSTOM_PROPERTY_DEFINITION)].flatMap(([, name = "", value = ""]) => {
    if (name.startsWith("--board-") || (path === THEME_OVERRIDES && OVERRIDABLE.has(name))) {
      return [];
    }
    if (!name.startsWith("--xy-") || path !== ROUTE_MAP) {
      return ["variableOverride" as const];
    }
    return [
      ...(FLOW_DERIVED.test(value.trim()) ? [] : (["flowTokenNotDerived"] as const)),
      ...(hooks.has(name) ? [] : (["unknownFlowVariable"] as const)),
    ];
  });
}

/** React Flow のクラスと図の枠（.lb-flow…）を書く所を route-map.css の1か所に閉じる */
function flowSelectorChecks(path: string, line: string): StyleKind[] {
  return FLOW_SELECTOR.test(line) && path !== ROUTE_MAP ? ["flowSelectorOutsideFlow"] : [];
}

/** 自前の変数の行。値は Astryx の変数1つかその整数倍。数を許すのは光の形の決めた名前だけ */
function ownTokenOk(line: string): boolean {
  const m = /^\s*(--board-[\w-]+)\s*:\s*([^;]*?)\s*;\s*$/.exec(line);
  if (m === null) {
    return false;
  }
  const [, name = "", value = ""] = m;
  return OWN_SHAPES.has(name) ? OWN_SHAPE_VALUE.test(value) : OWN_DERIVED_VALUE.test(value);
}

/** 色の値を書けるのは、決めた値かを別に確かめる上書きの1ファイルだけ */
const isColorLiteral = (path: string, line: string): boolean => path !== THEME_OVERRIDES && hasColorLiteral(line);

function lineChecks(path: string, line: string, hooks: ReadonlySet<string>): StyleKind[] {
  const kinds: StyleKind[] = [];
  if (isColorLiteral(path, line)) {
    kinds.push("colorLiteral");
  }
  if (LENGTH_LITERAL.test(line.replace(MEDIA_CONDITION, " "))) {
    kinds.push("lengthLiteral");
  }
  if (TYPOGRAPHY.test(line)) {
    kinds.push("typographyLiteral");
  }
  if (ASTRYX_INTERNALS.test(line) && !(path === THEME_OVERRIDES && OVERRIDE_SELECTOR.test(line))) {
    kinds.push("astryxInternals");
  }
  if (/@(?:-[a-z]+-)?keyframes\b/.test(line) && path !== SPIN_LIGHT) {
    kinds.push("keyframesOutsideLight");
  }
  if (MOTION_PROPERTY.test(line) && path !== SPIN_LIGHT) {
    kinds.push("motionOutsideLight");
  }
  if (STATUS_VAR.test(line) && path !== STATUS_MARK) {
    kinds.push("statusColorOutsideMark");
  }
  kinds.push(...definitionChecks(path, line, hooks), ...flowSelectorChecks(path, line));
  if (JAPANESE_STRING.test(line)) {
    kinds.push("japaneseInCss");
  }
  if (path === OWN_TOKENS && /^\s*--/.test(line) && !ownTokenOk(line)) {
    kinds.push("ownTokenNotDerived");
  }
  return kinds;
}

type DeclarationRules = ReadonlyMap<string, (value: string) => boolean>;

/** 塊ごとに「決めた選択子・決めた名前・決めた値」だけを許す。塊の外の字・知らない選択子・別の名前や値は違反 */
function blockChecks(source: string, rulesFor: (selector: string) => DeclarationRules | undefined): StyleViolation[] {
  const text = source.replace(/\/\*[\s\S]*?\*\//g, (c) => c.replace(/[^\n]/g, " "));
  const out: StyleViolation[] = [];
  const bad = (why: string, at: number): void => {
    out.push({ kind: "overrideBlockNotAllowed", line: text.slice(0, at).split("\n").length, text: why });
  };
  let rest = 0;
  for (const m of text.matchAll(/([^{}]*)\{([^{}]*)\}/g)) {
    const head = m[1] ?? "";
    const start = (m.index ?? 0) + head.length - head.trimStart().length;
    const selector = head.replace(/\s+/g, " ").trim();
    const rules = rulesFor(selector);
    if (rules === undefined) {
      bad(selector, start);
    }
    for (const decl of (m[2] ?? "")
      .split(";")
      .map((d) => d.trim())
      .filter((d) => d !== "")) {
      const colon = decl.indexOf(":");
      const ok =
        colon >= 0 &&
        rules?.get(decl.slice(0, colon).trim())?.(
          decl
            .slice(colon + 1)
            .trim()
            .replace(/\s+/g, " "),
        );
      if (rules !== undefined && ok !== true) {
        bad(decl, start);
      }
    }
    rest = (m.index ?? 0) + m[0].length;
  }
  if (text.slice(rest).trim() !== "") {
    bad(text.slice(rest).trim(), rest);
  }
  return out;
}

function overrideChecks(source: string): StyleViolation[] {
  return blockChecks(source, (selector) => {
    const allowed = OVERRIDE_BLOCKS.get(selector);
    return allowed === undefined
      ? undefined
      : new Map([...allowed].map(([name, value]) => [name, (v: string) => v === value]));
  });
}

const FONT_OVERRIDE_NAMES = ["--font-family-heading", "--font-family-body"];
const THEME_FONTS_IMPORT = /@import[^;]*theme-matcha\/fonts/;

const FONT_FACE_RULES: DeclarationRules = new Map([
  ["font-family", (v) => /^['"]JetBrains Mono['"]$/.test(v)],
  ["font-style", (v) => v === "normal"],
  ["font-display", (v) => v === "fallback"],
  ["font-weight", (v) => /^[4-7]00$/.test(v)],
  [
    "src",
    (v) =>
      /^url\((['"])\.\.\/\.\.\/\.\.\/node_modules\/@astryxdesign\/theme-matcha\/fonts\/jetbrains-mono-[\w-]+\.woff2\1\) format\((['"])woff2\2\)$/.test(
        v,
      ),
  ],
  ["unicode-range", (v) => /^U\+[0-9A-F-]+(?:\s*,\s*U\+[0-9A-F-]+)*$/.test(v)],
]);

/** 字の形のファイルは @font-face の塊だけを持ち、JetBrains Mono とテーマの woff2 のほかを読ませない */
function fontFaceChecks(source: string): StyleViolation[] {
  return blockChecks(source, (selector) => (selector === "@font-face" ? FONT_FACE_RULES : undefined));
}

/** 書体の2変数の上書きを消すとテーマの筆記体・セリフに戻るため、[data-astryx-theme] の塊に2つとも在ることを求める */
function fontOverrideChecks(source: string): StyleViolation[] {
  const text = source.replace(/\/\*[\s\S]*?\*\//g, "");
  return FONT_OVERRIDE_NAMES.filter(
    (name) => !new RegExp(`\\[data-astryx-theme\\]\\s*\\{[^{}]*${name}\\s*:`).test(text),
  ).map((name) => ({ kind: "fontOverrideMissing", line: 1, text: name }));
}

const LIGHT_LEAD = /^\s*([^{};]+?),\s*$/;
const LIGHT_OPEN = /^\s*([^{}]+?)\s*\{\s*$/;

function allowedSelectors(text: string): boolean {
  return text
    .replace(/\s+/g, " ")
    .split(",")
    .every((part) => LIGHT_SELECTORS.has(part.trim()));
}

/** 1行の違反の種類。選択子の行は決めた物だけ、動きの宣言は光の縁の規則の中だけを許す */
function lightKind(text: string, stack: string[]): StyleKind | null {
  const lead = LIGHT_LEAD.exec(text)?.[1];
  const open = LIGHT_OPEN.exec(text)?.[1];
  if (lead === undefined && open !== undefined) {
    stack.push(open.replace(/\s+/g, " "));
  }
  const selector = lead ?? open;
  if (selector !== undefined) {
    return allowedSelectors(selector) ? null : "lightSelectorNotAllowed";
  }
  if (/\{/.test(text)) {
    return "lightSelectorNotAllowed";
  }
  if (/^\s*}/.test(text)) {
    stack.pop();
    return null;
  }
  return MOTION_PROPERTY.test(text) && !LIGHT_ANIMATED.has(stack.at(-1) ?? "") ? "motionNotOnLight" : null;
}

/** 回る光のファイルは、決めた選択子だけを持ち、animation は光の縁（::before）だけに付く。選択子の並びの前の行も見る */
function lightChecks(source: string): StyleViolation[] {
  const stack: string[] = [];
  return source.split("\n").flatMap((text, i) => {
    const kind = lightKind(text, stack);
    return kind === null ? [] : [{ kind, line: i + 1, text }];
  });
}

export function checkStyle(
  path: string,
  source: string,
  known: ReadonlySet<string>,
  hooks: ReadonlySet<string> = new Set(),
): StyleViolation[] {
  if (!path.startsWith(THEME_DIR)) {
    return [{ kind: "cssOutsideTheme", line: 1, text: path }];
  }
  const out: StyleViolation[] = source.split("\n").flatMap((text, i) => [
    ...lineChecks(path, text, hooks)
      .filter((kind) => !(kind === "typographyLiteral" && path === FONT_FACES))
      .map((kind) => ({ kind, line: i + 1, text })),
    ...(THEME_FONTS_IMPORT.test(text) ? [{ kind: "themeFontsImported" as const, line: i + 1, text }] : []),
    ...[...text.matchAll(VAR_USE)]
      .filter((m) => !known.has(m[1] ?? ""))
      .map(() => ({ kind: "unknownVariable" as const, line: i + 1, text })),
  ]);
  if (path === SPIN_LIGHT) {
    out.push(...lightChecks(source));
  }
  if (path === THEME_OVERRIDES) {
    out.push(...overrideChecks(source), ...fontOverrideChecks(source));
  }
  if (path === FONT_FACES) {
    out.push(...fontFaceChecks(source));
  }
  if (path === SPIN_LIGHT && !/@media\s*\(\s*prefers-reduced-motion\s*:\s*reduce\s*\)/.test(source)) {
    out.push({ kind: "lightWithoutReducedMotion", line: 1, text: path });
  }
  return out;
}

const MESSAGES: Record<StyleKind, string> = {
  cssOutsideTheme: "CSS は src/interface/theme/ にだけ置く（AX5）",
  colorLiteral: "色を直に書かない（AX2）。Astryx の色の変数（--color-…）を var() で使う",
  lengthLiteral:
    "長さを直に書かない（AX2）。間隔・角丸は Astryx の変数（--spacing-…・--radius-…）を使う。@media の幅だけは書ける",
  typographyLiteral: "字の大きさ・太さ・行間・書体は Astryx の変数だけで決める（AX2）",
  unknownVariable: "Astryx のテーマにも board-tokens.css にも無い変数を使っている（AX3）。綴りを確かめる",
  ownTokenNotDerived:
    "board-tokens.css の変数は --board- で始め、値は Astryx の変数1つ（かその整数倍の calc）にする（AX3）。数だけを許すのは光の形の名前の決まった物だけ",
  astryxInternals:
    "Astryx の部品の中身を CSS で上書きしない（AX4）。クラス名の選択子を書かず、部品の props で変える。例外は theme-overrides.css のボタンの角丸1つだけ",
  keyframesOutsideLight: "動き（@keyframes）は spin-light.css だけ（AC4）。回る光のほかに動きを足さない",
  motionOutsideLight: "animation・transition は spin-light.css だけ（AC4）。動く物を CSS で増やさない",
  lightWithoutReducedMotion:
    "spin-light.css に @media (prefers-reduced-motion: reduce) の節が要る（AC4）。動きを減らす設定では回さず縁だけ残す",
  variableOverride:
    "CSS 変数は --board- で始まる自前のものだけを board-tokens.css に定義する（AX3）。Astryx の変数（--color-…・--spacing-… など）を上書きしない。例外は theme-overrides.css の見出しの行間3つ・見出しと本文の書体2つ・ボタンの角丸・白とグレーの配色だけ",
  japaneseInCss: "CSS の文字列に日本語を書かない（VC2）。画面の言葉は ui-labels.ts に置く",
  lightSelectorNotAllowed: "spin-light.css に置ける選択子は回る光の物だけ（AC4）。ほかの要素を光らせる規則を足さない",
  motionNotOnLight: "animation・transition は光の縁（.lb-light[data-light]::before）の規則の中だけ（AC4）",
  flowTokenNotDerived:
    "--xy- の変数の値は Astryx か --board- の変数1つだけにする（AX3）。React Flow の色・線を Astryx のテーマに結ぶため",
  unknownFlowVariable:
    "React Flow の base.css が受けない --xy- の変数を定義している（AX3）。綴りを確かめる（-default は既定の値の置き場で、上書きしない）",
  flowSelectorOutsideFlow:
    "React Flow のクラス（.react-flow…）と図の枠（.lb-flow…）を書けるのは route-map.css だけ（AX4）。図の見た目を1か所に閉じる",
  overrideBlockNotAllowed:
    "theme-overrides.css は、決めた選択子（[data-astryx-theme]・[data-astryx-theme] .astryx-button）の塊に、決めた名前・決めた値の宣言だけを置く（AX3・AX4）。見出しの行間3つ（1.3）・見出しと本文の書体2つ（日本語ゴシック体）・ボタンの角丸1つ・配色の決めた値だけ。fonts.css は JetBrains Mono の @font-face だけ",
  fontOverrideMissing:
    "theme-overrides.css の [data-astryx-theme] の塊に、見出しと本文の書体の変数（--font-family-heading・--font-family-body）の上書きが要る（AX3）。消すとテーマの筆記体・セリフに戻る",
  themeFontsImported:
    "テーマの fonts.css（@astryxdesign/theme-matcha/fonts.css）を読まない（DE3）。ライセンスの文の無い字の形が dist に入る。等幅は自前の fonts.css だけで読む",
  statusColorOutsideMark:
    "状態の色の変数は status-mark.css だけで使う（AC3）。状態は StatusMark で記号と言葉を添えて出す",
};

function cssPaths(): string[] {
  return execFileSync("git", ["ls-files", "--cached", "--others", "--exclude-standard", "-z", "--", "*.css"], {
    encoding: "utf8",
  })
    .split("\0")
    .filter((p) => p !== "" && !p.startsWith("lint/tests/") && !p.startsWith("dist/"));
}

function main(): number {
  const args = process.argv.slice(2);
  const paths = (args.length > 0 ? args : cssPaths()).filter((p) => existsSync(p));
  const own = [OWN_TOKENS, STATUS_MARK].filter((p) => existsSync(p)).map((p) => readFileSync(p, "utf8"));
  const known = new Set([...astryxVariables(), ...definedVariables(own)]);
  const hooks = flowHooks();
  const report = paths.flatMap((p) =>
    checkStyle(p, readFileSync(p, "utf8"), known, hooks).map(
      (v) => `${p}:${v.line}: [${v.kind}] ${MESSAGES[v.kind]}\n    ${v.text.trim()}`,
    ),
  );
  if (report.length > 0) {
    process.stderr.write(`${report.join("\n")}\n\n見た目の値の検査: ${report.length} 件\n`);
    return 1;
  }
  return 0;
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  process.exit(main());
}
