import { FreeText } from "./free-text";

/** 新設: PR の本文の1部分。生の字の HTML を画面へ渡さないために、境目で並びに分ける（流用しない） */
export type BodyPart =
  | { readonly kind: "text"; readonly text: FreeText }
  | { readonly kind: "figure" }
  | { readonly kind: "video" }
  | { readonly kind: "fold"; readonly title: FreeText; readonly parts: readonly BodyPart[] };

const MAX_DEPTH = 8;

const FENCE = String.raw`^[ \t]*(?<fence>\x60{3,}|~{3,})(?<info>[^\n]*)`;
const COMMENT = String.raw`<!--[\s\S]*?-->`;
const CODE = String.raw`(?<!\x60)(?<ticks>\x60+)(?!\x60)(?:(?!\n[ \t]*\n)[\s\S])*?(?<!\x60)\k<ticks>(?!\x60)`;
const TAG = String.raw`<(?<close>\/?)(?<name>[A-Za-z][A-Za-z0-9]*)(?<attrs>(?:\s(?:"[^"]*"|'[^']*'|[^<>"'])*)?)\/?>`;

const VIDEO_START = "<!-- loop-board:video:start ";
const VIDEO_END = /^<!-- loop-board:video:end -->[ \t]*$/gm;

const STRIPPED = new Set(["p", "div", "span", "b", "strong", "i", "em", "sub", "sup", "kbd", "a"]);
const TABLE = new Set(["table", "thead", "tbody", "tr", "th", "td"]);

/** 新設: 組み立ての途中の折りたたみ1つ。閉じるまで中身が増える（流用しない） */
type Frame = { title: string; titled: boolean; readonly parts: BodyPart[] };

const attribute = (attrs: string, name: string): string => {
  const found = new RegExp(String.raw`\s${name}\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`, "i").exec(attrs);
  return found?.[1] ?? found?.[2] ?? found?.[3] ?? "";
};

/** 画像は出さずにリンクにする。括弧と空白は Markdown のリンクを壊すので置き換える */
function imageLink(attrs: string): string {
  const src = attribute(attrs, "src");
  const alt = attribute(attrs, "alt");
  if (src === "") {
    return alt;
  }
  const target = src.replaceAll(" ", "%20").replaceAll("(", "%28").replaceAll(")", "%29");
  return `[${(alt === "" ? src : alt).replaceAll(/[[\]]/g, "\\$&")}](${target})`;
}

const bolded = (cell: string): string => {
  const line = cell.replaceAll(/\s+/g, " ").trim();
  return line === "" || (line.startsWith("**") && line.endsWith("**")) ? line : `**${line}**`;
};

/** 本文を頭から読んで、部分の並びを組み立てる */
class Body {
  readonly #root: Frame = { title: "", titled: true, parts: [] };
  readonly #open: Frame[] = [];
  #text = "";
  #gap = false;
  #overflow = 0;
  #summary = false;
  #headerFrom: number | null = null;

  get #frame(): Frame {
    return this.#open.at(-1) ?? this.#root;
  }

  write(chunk: string): void {
    if (this.#summary) {
      this.#frame.title += chunk;
      return;
    }
    if (!this.#gap) {
      this.#text += chunk;
      return;
    }
    const rest = chunk.trimStart();
    if (rest !== "") {
      this.#text = this.#text.trim() === "" ? rest : `${this.#text.trimEnd()}\n\n${rest}`;
      this.#gap = false;
    }
  }

  figure(): void {
    this.#summary = false;
    this.#flush();
    if (this.#frame.parts.at(-1)?.kind !== "figure") {
      this.#frame.parts.push({ kind: "figure" });
    }
  }

  video(): void {
    this.#summary = false;
    this.#flush();
    this.#frame.parts.push({ kind: "video" });
  }

  /** 知らないタグは字のまま残す。`<ブランチ名>` のような書き方を消さないため */
  tag(raw: string, name: string, closing: boolean, attrs: string): void {
    if (name === "details") {
      this.#details(closing);
    } else if (name === "summary") {
      this.#summaryTag(closing);
    } else if (TABLE.has(name)) {
      this.#cell(name, closing);
    } else if (name === "br") {
      this.write("\n");
    } else if (name === "img") {
      this.write(imageLink(attrs));
    } else if (!STRIPPED.has(name)) {
      this.write(raw);
    }
  }

  end(): readonly BodyPart[] {
    this.#endHeader();
    this.#flush();
    while (this.#open.length > 0) {
      this.#close();
    }
    return this.#root.parts;
  }

  #details(closing: boolean): void {
    this.#summary = false;
    this.#endHeader();
    this.#flush();
    if (!closing) {
      this.#enter();
    } else if (this.#overflow > 0) {
      this.#overflow -= 1;
    } else {
      this.#close();
    }
  }

  #enter(): void {
    if (this.#open.length < MAX_DEPTH) {
      this.#open.push({ title: "", titled: false, parts: [] });
    } else {
      this.#overflow += 1;
    }
  }

  #close(): void {
    const done = this.#open.pop();
    if (done === undefined) {
      return;
    }
    const title = new FreeText(done.title.replaceAll(/\s+/g, " ").trim());
    this.#frame.parts.push({ kind: "fold", title, parts: done.parts });
  }

  /** 題にできるのは折りたたみごとに1つ。外れた summary はタグだけ外して、中の字を本文に残す */
  #summaryTag(closing: boolean): void {
    const frame = this.#frame;
    if (closing) {
      this.#summary = false;
    } else if (!frame.titled && this.#overflow === 0) {
      frame.titled = true;
      this.#summary = true;
    }
  }

  /** 段落の空けで末尾の空白が削れるので、見出しの始まりは空白を除いた長さから数えないと語が割れる */
  #cell(name: string, closing: boolean): void {
    this.#endHeader();
    this.#gap = true;
    if (name === "th" && !closing) {
      this.#headerFrom = this.#text.trimEnd().length;
    }
  }

  #endHeader(): void {
    const from = this.#headerFrom;
    this.#headerFrom = null;
    if (from === null) {
      return;
    }
    const cell = bolded(this.#text.slice(from));
    const before = this.#text.slice(0, from).trimEnd();
    this.#text = before === "" || cell === "" ? `${before}${cell}` : `${before}\n\n${cell}`;
  }

  #flush(): void {
    const text = this.#text.replace(/^(?:[ \t]*\n)+/, "").trimEnd();
    if (text !== "") {
      this.#frame.parts.push({ kind: "text", text: new FreeText(text) });
    }
    this.#text = "";
    this.#gap = false;
    this.#headerFrom = null;
  }
}

const group = (found: RegExpExecArray, name: string): string => found.groups?.[name] ?? "";

/** 囲みの中のタグは読まない。閉じの無い囲みは最後まで続く */
function fenced(body: Body, source: string, at: number, open: RegExpExecArray): number {
  const fence = group(open, "fence");
  const info = group(open, "info");
  const closer = new RegExp(String.raw`^[ \t]*${fence.charAt(0)}{${String(fence.length)},}[ \t]*$`, "gm");
  closer.lastIndex = at;
  const found = closer.exec(source);
  const end = found === null ? source.length : found.index + found[0].length;
  if (info.trim().split(/\s/)[0] === "mermaid") {
    body.figure();
  } else {
    body.write(source.slice(open.index, end));
  }
  return end;
}

/** 同じ行で閉じるバッククォートは行内のコードで中のタグを読まない。閉じなければ記号だけを字にする */
function inlineCode(source: string, at: number, ticks: string): string {
  const code = new RegExp(CODE, "y");
  code.lastIndex = at;
  const found = code.exec(source)?.[0];
  return found === undefined || found.includes("\n") ? ticks : found;
}

/** 目印の間は URL と目印の字を出さない。終わりの目印が無ければ、ただのコメントとして読む */
function videoEndAt(source: string, found: RegExpExecArray): number | null {
  const atLineStart = found.index === 0 || source[found.index - 1] === "\n";
  if (!(atLineStart && found[0].startsWith(VIDEO_START))) {
    return null;
  }
  const end = new RegExp(VIDEO_END);
  end.lastIndex = found.index + found[0].length;
  const closed = end.exec(source);
  return closed === null ? null : closed.index + closed[0].length;
}

/** 次に読み始める所を返す。同じ行で閉じるバッククォートは、囲みにすると残りの本文を飲み込む */
function consume(body: Body, source: string, found: RegExpExecArray, end: number): number {
  const fence = group(found, "fence");
  const name = group(found, "name");
  const raw = found[0];
  if (fence !== "") {
    if (fence.startsWith("`") && group(found, "info").includes("`")) {
      const start = found.index + raw.indexOf(fence);
      const text = inlineCode(source, start, fence);
      body.write(text);
      return start + text.length;
    }
    return fenced(body, source, end, found);
  }
  if (name !== "") {
    body.tag(raw, name.toLowerCase(), group(found, "close") === "/", group(found, "attrs"));
    return end;
  }
  return other(body, source, found, end);
}

/** タグでも囲みでもない、コメントと行内のコード */
function other(body: Body, source: string, found: RegExpExecArray, end: number): number {
  const raw = found[0];
  if (!raw.startsWith("<!--")) {
    body.write(raw);
    return end;
  }
  const video = videoEndAt(source, found);
  if (video === null) {
    return end;
  }
  body.video();
  return video;
}

/** PR の本文を、字・図・動画・折りたたみの並びに分ける */
export function bodyParts(body: string): readonly BodyPart[] {
  const source = body.replaceAll("\r\n", "\n");
  const token = new RegExp(`${FENCE}|${COMMENT}|${CODE}|${TAG}`, "gm");
  const out = new Body();
  let at = 0;
  for (let found = token.exec(source); found !== null; found = token.exec(source)) {
    out.write(source.slice(at, found.index));
    at = consume(out, source, found, token.lastIndex);
    token.lastIndex = at;
  }
  out.write(source.slice(at));
  return out.end();
}
