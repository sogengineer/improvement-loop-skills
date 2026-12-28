export type RawComment =
  | { kind: "line"; start: number; end: number; line: number; text: string; trailing: boolean }
  | { kind: "block"; start: number; end: number; line: number; text: string; trailing: boolean };

const REGEX_PRECEDERS = new Set([
  "(",
  ",",
  "=",
  ":",
  "[",
  "!",
  "&",
  "|",
  "?",
  "{",
  "}",
  ";",
  "+",
  "-",
  "*",
  "%",
  "<",
  ">",
  "~",
  "^",
]);
const REGEX_KEYWORDS = /(?:^|[^\w$])(?:return|typeof|case|do|else|in|of|new|delete|void|throw|yield|await)$/;
const JSX_TEXT_BEFORE = /<\/?[A-Za-z][^<>]*>[^<>{}();=,]*$/;
const JSX_CLOSING_AFTER = /^[^\n]*<\/[A-Za-z]/;

type ScriptScan = {
  readonly source: string;
  readonly jsx: boolean;
  readonly out: RawComment[];
  readonly templateDepth: number[];
  i: number;
  line: number;
  lineHasCode: boolean;
  lastSignificant: string;
};

function advanceLine(scan: ScriptScan, ch: string): void {
  if (ch === "\n") {
    scan.line += 1;
    scan.lineHasCode = false;
  }
}

function isJsxTextSlashes(scan: ScriptScan): boolean {
  const { source, i } = scan;
  return (
    scan.jsx &&
    JSX_TEXT_BEFORE.test(source.slice(source.lastIndexOf("\n", i - 1) + 1, i)) &&
    JSX_CLOSING_AFTER.test(source.slice(i + 2))
  );
}

function readLineComment(scan: ScriptScan): void {
  const { source, i } = scan;
  const end = source.indexOf("\n", i);
  const stop = end === -1 ? source.length : end;
  scan.out.push({
    kind: "line",
    start: i,
    end: stop,
    line: scan.line,
    text: source.slice(i + 2, stop),
    trailing: scan.lineHasCode,
  });
  scan.i = stop;
}

function readBlockComment(scan: ScriptScan): void {
  const { source, i } = scan;
  const end = source.indexOf("*/", i + 2);
  const stop = end === -1 ? source.length : end;
  scan.out.push({
    kind: "block",
    start: i,
    end: Math.min(stop + 2, source.length),
    line: scan.line,
    text: source.slice(i + 2, stop),
    trailing: scan.lineHasCode,
  });
  for (const c of source.slice(i, stop + 2)) {
    advanceLine(scan, c);
  }
  scan.i = stop + 2;
}

function scanComment(scan: ScriptScan, ch: string, next: string): boolean {
  if (ch !== "/") {
    return false;
  }
  if (next === "/" && isJsxTextSlashes(scan)) {
    scan.i += 2;
    scan.lineHasCode = true;
    return true;
  }
  if (next === "/") {
    readLineComment(scan);
    return true;
  }
  if (next === "*") {
    readBlockComment(scan);
    return true;
  }
  return false;
}

function scanQuoted(scan: ScriptScan, ch: string): boolean {
  if (ch !== '"' && ch !== "'") {
    return false;
  }
  scan.i = skipQuoted(scan.source, scan.i, ch);
  scan.lineHasCode = true;
  scan.lastSignificant = "a";
  return true;
}

function readTemplateChunk(scan: ScriptScan): void {
  const { source } = scan;
  while (scan.i < source.length) {
    const c = source[scan.i] ?? "";
    if (c === "\\") {
      scan.i += 2;
      continue;
    }
    if (c === "`") {
      scan.i += 1;
      return;
    }
    if (c === "$" && source[scan.i + 1] === "{") {
      scan.templateDepth.push(0);
      scan.i += 2;
      return;
    }
    advanceLine(scan, c);
    scan.i += 1;
  }
}

function scanTemplate(scan: ScriptScan, ch: string): boolean {
  const resumes = ch === "}" && scan.templateDepth.length > 0 && scan.templateDepth.at(-1) === 0;
  if (ch !== "`" && !resumes) {
    return false;
  }
  if (ch === "}") {
    scan.templateDepth.pop();
  }
  scan.i += 1;
  readTemplateChunk(scan);
  scan.lineHasCode = true;
  scan.lastSignificant = "a";
  return true;
}

function countTemplateBrace(scan: ScriptScan, ch: string): void {
  const { templateDepth } = scan;
  if (ch === "{" && templateDepth.length > 0) {
    templateDepth[templateDepth.length - 1] = (templateDepth.at(-1) ?? 0) + 1;
  } else if (ch === "}" && templateDepth.length > 0) {
    templateDepth[templateDepth.length - 1] = (templateDepth.at(-1) ?? 0) - 1;
  }
}

function scanRegex(scan: ScriptScan, ch: string): boolean {
  const { source, i, lastSignificant } = scan;
  const startsRegex =
    ch === "/" &&
    (lastSignificant === "" ||
      REGEX_PRECEDERS.has(lastSignificant) ||
      REGEX_KEYWORDS.test(source.slice(Math.max(0, i - 8), i).trimEnd()));
  if (!startsRegex) {
    return false;
  }
  scan.i = skipRegex(source, i);
  scan.lineHasCode = true;
  scan.lastSignificant = "a";
  return true;
}

function scanPlain(scan: ScriptScan, ch: string): void {
  advanceLine(scan, ch);
  if (!/\s/.test(ch)) {
    scan.lineHasCode = true;
    scan.lastSignificant = /[\w$)\]]/.test(ch) ? "a" : ch;
  }
  scan.i += 1;
}

/** 文字列・テンプレート・正規表現・JSX の文の中の // をコメントと取り違えないよう、字句を順に読む */
export function scriptComments(source: string, jsx = false): RawComment[] {
  const scan: ScriptScan = {
    source,
    jsx,
    out: [],
    templateDepth: [],
    i: 0,
    line: 1,
    lineHasCode: false,
    lastSignificant: "",
  };
  while (scan.i < source.length) {
    const ch = source[scan.i] ?? "";
    const next = source[scan.i + 1] ?? "";
    if (scanComment(scan, ch, next) || scanQuoted(scan, ch) || scanTemplate(scan, ch)) {
      continue;
    }
    countTemplateBrace(scan, ch);
    if (scanRegex(scan, ch)) {
      continue;
    }
    scanPlain(scan, ch);
  }
  return scan.out;
}

function skipQuoted(source: string, start: number, quote: string): number {
  let i = start + 1;
  while (i < source.length) {
    const c = source[i];
    if (c === "\\") {
      i += 2;
      continue;
    }
    if (c === quote || c === "\n") {
      return i + 1;
    }
    i += 1;
  }
  return i;
}

function skipRegex(source: string, start: number): number {
  let i = start + 1;
  let inClass = false;
  while (i < source.length) {
    const c = source[i];
    if (c === "\\") {
      i += 2;
      continue;
    }
    if (c === "\n") {
      return i;
    }
    if (c === "[") {
      inClass = true;
    } else if (c === "]") {
      inClass = false;
    } else if (c === "/" && !inClass) {
      return i + 1;
    }
    i += 1;
  }
  return i;
}

function matchingParen(source: string, open: number): number {
  let depth = 0;
  for (let i = open; i < source.length; i += 1) {
    const c = source[i];
    if (c === "(") {
      depth += 1;
    } else if (c === ")") {
      depth -= 1;
      if (depth === 0) {
        return i;
      }
    }
  }
  return -1;
}

const FUNCTION_OR_CLASS =
  /^(export\s+)?(default\s+)?(declare\s+)?(abstract\s+)?(async\s+)?(function\b|class\b)|^(export\s+)?(default\s+)?(async\s+)?(function\s*\*)/;
const CONST_HEAD = /^(export\s+)?const\s+[\w$]+(\s*:[^=]+)?\s*=\s*(async\s+)?/;
const METHOD_HEAD =
  /^((public|private|protected|static|async|override|readonly|get|set)\s+)*\*?(#?[\w$]+|\[[^\]]+\])\s*(<[^>]*>)?\(/;
const NOT_METHOD = /^(if|for|while|switch|catch|return|await|typeof|new|super|function)\b/;

/** 戻り値の型に入れ子の {} や ; を含むオブジェクト型があっても、宣言の本体の始まりまで読み進める */
function afterReturnType(text: string, body: "=>" | "{"): "=>" | "{" | null {
  const head = /^\s*/.exec(text)?.[0].length ?? 0;
  if (text[head] !== ":") {
    return text.startsWith("=>", head) ? "=>" : text[head] === "{" ? "{" : null;
  }
  return bodyAfterTypeAnnotation(text, head, body);
}

function bracketStep(c: string | undefined, before: string | undefined): number {
  if ("{(<[".includes(c ?? "")) {
    return 1;
  }
  return "})>]".includes(c ?? "") && !(c === ">" && before === "=") ? -1 : 0;
}

function bodyAfterTypeAnnotation(text: string, head: number, body: "=>" | "{"): "=>" | "{" | null {
  let depth = 0;
  for (let i = head + 1; i < text.length; i += 1) {
    const c = text[i];
    if (c === "=" && text[i + 1] === ">") {
      if (depth === 0 && body === "=>") {
        return "=>";
      }
      i += 1;
      continue;
    }
    if (c === "{" && depth === 0 && /[)\]>}\w]$/.test(text.slice(head + 1, i).trimEnd())) {
      return "{";
    }
    const step = bracketStep(c, text[i - 1]);
    if (step === 0 && (c === ";" || c === "=") && depth === 0) {
      return null;
    }
    depth += step;
  }
  return null;
}

function startsArrowFunction(rest: string): boolean {
  if (/^function\b/.test(rest) || /^[\w$]+\s*=>/.test(rest)) {
    return true;
  }
  const paren = /^(<[^>]*>)?\s*\(/.exec(rest);
  if (paren === null) {
    return false;
  }
  const close = matchingParen(rest, paren[0].length - 1);
  return close !== -1 && afterReturnType(rest.slice(close + 1), "=>") === "=>";
}

function startsMethod(rest: string): boolean {
  const head = METHOD_HEAD.exec(rest);
  if (head === null || NOT_METHOD.test(rest)) {
    return false;
  }
  const close = matchingParen(rest, head[0].length - 1);
  return close !== -1 && afterReturnType(rest.slice(close + 1), "{") === "{";
}

export function documentsFunctionOrClass(after: string): boolean {
  const gap = /^[ \t]*\r?\n?/.exec(after)?.[0] ?? "";
  const rest = after.slice(gap.length).replace(/^[ \t]+/, "");
  if (FUNCTION_OR_CLASS.test(rest)) {
    return true;
  }
  const constHead = CONST_HEAD.exec(rest);
  if (constHead !== null) {
    return startsArrowFunction(rest.slice(constHead[0].length));
  }
  return startsMethod(rest);
}
