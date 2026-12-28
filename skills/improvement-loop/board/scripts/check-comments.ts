import { execFileSync } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { documentsFunctionOrClass, type RawComment, scriptComments } from "./comment-scan.ts";

export type ViolationKind =
  | "comment"
  | "commentedOutCode"
  | "jsdocMultiline"
  | "jsdocTooLong"
  | "jsdocPlacement"
  | "suppression"
  | "suppressionOverBudget"
  | "suppressionWithoutReason"
  | "cssComment"
  | "jsoncMultiline";
export type CommentViolation = { kind: ViolationKind; line: number; text: string };

export const JSDOC_MAX_LENGTH = 100;

const SCRIPT_FILE = /\.(ts|tsx|mts|js|mjs|grit)$/;
const CSS_FILE = /\.css$/;
const JSONC_FILE = /\.jsonc$/;
const NOT_CHECKED = [/^lint\/tests\//, /^dist\//];

export const SUPPRESSION_BUDGET: Readonly<Record<string, Readonly<Record<string, number>>>> = {};

const LINE_DIRECTIVE = /^\/\s*<reference\s+(path|types|lib)="[^"]*"\s*\/>\s*$|^\s*@vitest-environment\s+\S+\s*$/;
const BLOCK_DIRECTIVE = /^\s*@vite-ignore\s*$/;
const BUDGETED =
  /^[\s*]*(?:biome-ignore(?:-all|-start|-end)?\s+([^\s:]+)|oxlint-disable(?:-next-line)?\s+(\S+)|@ts-expect-error)/;
const REASON =
  /^[\s*]*(?:biome-ignore(?:-all|-start|-end)?\s+[^:]*:(.*)|oxlint-disable(?:-next-line)?\s+\S.*?\s--(?=\s|$)(.*)|@ts-expect-error(.*))$/s;
const NEVER = /^[\s*]*(?:@ts-ignore|@ts-nocheck|eslint-disable|oxlint-disable(?:-next-line)?\s*$)/;
const CODE_LIKE = /^(const |let |var |import |export |return |if \(|for \(|await |console\.)|[;{}]\s*$/;
const NEW_TYPE_REASON = /^\*\s*新設:/;
const TYPE_DECLARATION = /^\s*(?:export\s+)?(?:declare\s+)?(?:type|interface)\s/;

type Budget = Map<string, number>;

function budgetKey(c: RawComment): string {
  const m = BUDGETED.exec(c.text);
  return m?.[1] ?? m?.[2] ?? "@ts-expect-error";
}

/** 記号だけの理由・雛形の <理由> のままの理由は外した理由を辿れないため、空と同じに扱う */
function hasReason(c: RawComment): boolean {
  const m = REASON.exec(c.text);
  const reason = (m?.[1] ?? m?.[2] ?? m?.[3] ?? "").replace(/\*\/\s*$/, "").trim();
  return !/^<[^<>]*>$/u.test(reason) && /[\p{L}\p{N}]/u.test(reason);
}

/** 抑制は件数で数えるため予算を使い切った後のものだけを違反にし、理由は鍵に入れず予算を増やさない */
function judgeSuppression(path: string, c: RawComment, used: Budget): ViolationKind[] {
  if (NEVER.test(c.text)) {
    return ["suppression"];
  }
  if (!BUDGETED.test(c.text)) {
    return [];
  }
  const key = budgetKey(c);
  const count = (used.get(key) ?? 0) + 1;
  used.set(key, count);
  const kinds: ViolationKind[] = hasReason(c) ? [] : ["suppressionWithoutReason"];
  return count > (SUPPRESSION_BUDGET[path]?.[key] ?? 0) ? [...kinds, "suppressionOverBudget"] : kinds;
}

function isSuppression(c: RawComment): boolean {
  return NEVER.test(c.text) || BUDGETED.test(c.text);
}

function judgeJsDoc(source: string, c: RawComment): ViolationKind | null {
  const after = source.slice(c.end);
  const describesNewType = NEW_TYPE_REASON.test(c.text) && TYPE_DECLARATION.test(after);
  if (c.trailing || !(documentsFunctionOrClass(after) || describesNewType)) {
    return "jsdocPlacement";
  }
  if (c.text.includes("\n")) {
    return "jsdocMultiline";
  }
  const body = c.text.slice(1).trim();
  if (body === "") {
    return "comment";
  }
  return [...body].length > JSDOC_MAX_LENGTH ? "jsdocTooLong" : null;
}

function judge(path: string, source: string, c: RawComment, used: Budget): ViolationKind[] {
  if ((c.kind === "line" && LINE_DIRECTIVE.test(c.text)) || (c.kind === "block" && BLOCK_DIRECTIVE.test(c.text))) {
    return [];
  }
  if (isSuppression(c)) {
    return judgeSuppression(path, c, used);
  }
  if (c.kind === "block" && c.text.startsWith("*") && c.text !== "*") {
    const kind = judgeJsDoc(source, c);
    return kind === null ? [] : [kind];
  }
  return [CODE_LIKE.test(c.text.trim()) ? "commentedOutCode" : "comment"];
}

/** CSS には関数が無く JSDoc を置ける所が無いため、コメントは全部止める */
function cssComments(source: string): CommentViolation[] {
  return [...source.matchAll(/\/\*[\s\S]*?\*\//g)].map((m) => ({
    kind: "cssComment",
    line: source.slice(0, m.index).split("\n").length,
    text: m[0],
  }));
}

/** 設定ファイルのコメントは1行の要点だけにするため、// の行が続いたら2行目から止める */
function jsoncComments(source: string): CommentViolation[] {
  const lines = source.split("\n");
  return lines.flatMap((text, i) =>
    /^\s*\/\//.test(text) && /^\s*\/\//.test(lines[i - 1] ?? "")
      ? [{ kind: "jsoncMultiline" as const, line: i + 1, text }]
      : [],
  );
}

export function checkSource(path: string, source: string): CommentViolation[] {
  if (JSONC_FILE.test(path)) {
    return jsoncComments(source);
  }
  if (CSS_FILE.test(path)) {
    return cssComments(source);
  }
  const used: Budget = new Map();
  return scriptComments(source, path.endsWith(".tsx")).flatMap((c) =>
    judge(path, source, c, used).map((kind) => ({ kind, line: c.line, text: c.text })),
  );
}

const HOW_TO_WRITE =
  "関数・クラスの意図は直前の1行の /** 要点 */ に、守らせたい決まりは lint・検査のメッセージに、振る舞いはテストの名前に、設計判断は DECISIONS.md に書く";

const MESSAGES: Record<ViolationKind, string> = {
  comment: `コメントは書かない（CM1）。${HOW_TO_WRITE}`,
  commentedOutCode: "コメントアウトしたコードは消す（CM2）。戻すときは git の履歴から取る",
  jsdocMultiline: `JSDoc は物理的に1行の /** 要点 */ だけ（${JSDOC_MAX_LENGTH}字以内、CM1）。意図を1文にまとめ、名前の言い直しや何をするかは書かない`,
  jsdocTooLong: `JSDoc は ${JSDOC_MAX_LENGTH}字以内に意図の要点だけをまとめる（CM1）。経緯や何をするかは書かない`,
  jsdocPlacement:
    "JSDoc を置けるのは、クラス・関数・メソッド・関数を入れた const の直前と、「新設:」で始めた type・interface の直前だけ（CM1・CM5）",
  suppression:
    "抑制コメントは足さない（CM3）。@ts-ignore・@ts-nocheck・規則を名指ししない抑制は予算があっても書かない。メッセージのとおりにコードを直す",
  suppressionOverBudget:
    "抑制コメントがこのファイルの予算（scripts/check-comments.ts の SUPPRESSION_BUDGET）を超えた（CM3）。コードを直すか、予算の行を足して PR に理由を書く",
  suppressionWithoutReason:
    "理由の無い抑制（CM3）。規則名の後ろに外す理由を同じコメントに書く。例: // biome-ignore lint/suspicious/noExplicitAny: <理由>・// oxlint-disable-next-line <規則> -- <理由>・// @ts-expect-error <理由>。理由は予算を増やさない",
  jsoncMultiline: "設定ファイルのコメントは1行の要点だけ（CM1）。続けて書かず、長い理由は CONVENTIONS.md に置く",
  cssComment: "CSS にコメントを書かない（CM1）。値は Astryx の変数の名前で意図を伝える",
};

export function formatViolation(path: string, v: CommentViolation): string {
  const first =
    v.text
      .split("\n")
      .map((l) => l.replace(/^\s*\*?\s?/, "").trim())
      .find((l) => l !== "") ?? "";
  return `${path}:${v.line}: [${v.kind}] ${MESSAGES[v.kind]}\n    ${first}`;
}

export function isTarget(path: string): boolean {
  return (
    (SCRIPT_FILE.test(path) || CSS_FILE.test(path) || JSONC_FILE.test(path)) && !NOT_CHECKED.some((p) => p.test(path))
  );
}

function trackedPaths(): string[] {
  return execFileSync("git", ["ls-files", "--cached", "--others", "--exclude-standard", "-z", "."], {
    encoding: "utf8",
  })
    .split("\0")
    .filter((p) => p !== "");
}

function main(): number {
  const args = process.argv.slice(2);
  const paths = (args.length > 0 ? args : trackedPaths()).filter((p) => isTarget(p) && existsSync(p));
  const report = paths.flatMap((p) => checkSource(p, readFileSync(p, "utf8")).map((v) => formatViolation(p, v)));
  if (report.length > 0) {
    process.stderr.write(`${report.join("\n")}\n\nコメントの検査: ${report.length} 件\n`);
    return 1;
  }
  return 0;
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  process.exit(main());
}
