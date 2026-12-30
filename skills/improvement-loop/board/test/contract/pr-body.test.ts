import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { type BodyPart, bodyParts } from "@/contract/pr-body";

type Plain =
  | string
  | { readonly fold: string; readonly parts: readonly Plain[] }
  | { readonly figure: true }
  | { readonly video: true };

const plain = (part: BodyPart): Plain => {
  switch (part.kind) {
    case "text":
      return part.text.reveal();
    case "figure":
      return { figure: true };
    case "video":
      return { video: true };
    case "fold":
      return { fold: part.title.reveal(), parts: part.parts.map(plain) };
  }
};
const read = (body: string): readonly Plain[] => bodyParts(body).map(plain);
const fence = "```";

describe("コードの囲み", () => {
  it("中のタグは読まず、字のまま残す", () => {
    const body = `前\n\n${fence}html\n<details><summary>x</summary><br>\n${fence}\n後`;
    expect(read(body)).toEqual([body]);
    expect(read("~~~~\n~~~\n<br>\n~~~~")).toEqual(["~~~~\n~~~\n<br>\n~~~~"]);
    expect(read(`${fence}\n<br>`)).toEqual([`${fence}\n<br>`]);
    expect(read("行の中の `<br>` と ``<details>`` は残る")).toEqual(["行の中の `<br>` と ``<details>`` は残る"]);
    expect(read("``` a ``` の後の<br>次")).toEqual(["``` a ``` の後の\n次"]);
  });

  it("行の頭で3個ずつに挟んで同じ行で閉じる字は、行内のコードとして中のタグを読まない", () => {
    const line = `${fence}<details>${fence} は字`;
    expect(read(`${line}\n後<br>次`)).toEqual([`${line}\n後\n次`]);
    expect(read(`${fence} a <br> ${fence}`)).toEqual([`${fence} a <br> ${fence}`]);
  });

  it("同じ行で閉じなければ、先頭の記号だけを字にして続きのタグを読む", () => {
    expect(read(`${fence} a \` <br>次`)).toEqual([`${fence} a \` \n次`]);
    expect(read(`${fence} a \`<br>\n${fence}`)).toEqual([`${fence} a \`\n\n${fence}`]);
  });

  it("mermaid は図にし、続く図は1つにまとめる", () => {
    const figure = `${fence}mermaid\nflowchart LR\n  a --> b\n${fence}`;
    expect(read(`前\n${figure}\n\n${figure}\n後`)).toEqual(["前", { figure: true }, "後"]);
    expect(read(`~~~ mermaid\na`)).toEqual([{ figure: true }]);
  });
});

describe("折りたたみ", () => {
  it("題と中身に分ける。CRLF でも同じ", () => {
    const body = "<details>\r\n<summary><b>背景</b></summary>\r\n\r\n中身\r\n</details>\r\n後";
    expect(read(body)).toEqual([{ fold: "背景", parts: ["中身"] }, "後"]);
  });

  it("summary が無ければ題は空。閉じ忘れは最後で閉じ、余った閉じは捨てる", () => {
    expect(read("</details>a<details>b<details><summary>c</details>d")).toEqual([
      "a",
      { fold: "", parts: ["b", { fold: "c", parts: [] }, "d"] },
    ]);
  });

  it("2つめの summary と、折りたたみの外の summary は、タグだけ外す", () => {
    expect(read("<summary>外</summary>")).toEqual(["外"]);
    expect(read("<details><summary>a</summary><summary>b</summary></details>")).toEqual([{ fold: "a", parts: ["b"] }]);
  });

  it("入れ子は8階層まで。深い物は8階層目に平らに入れる", () => {
    const body = `${"<details><summary>t</summary>".repeat(10)}底${"</details>".repeat(10)}後`;
    let level = read(body);
    let depth = 0;
    while (typeof level[0] === "object" && "fold" in level[0]) {
      depth += 1;
      expect(level.at(0)).toMatchObject({ fold: "t" });
      if (depth === 1) {
        expect(level[1]).toBe("後");
      }
      level = level[0].parts;
    }
    expect(depth).toBe(8);
    expect(level).toEqual(["t", "t底"]);
  });

  it("中の図は、折りたたみの中に入る", () => {
    expect(read(`<details><summary>図\n${fence}mermaid\na\n${fence}\n</details>`)).toEqual([
      { fold: "図", parts: [{ figure: true }] },
    ]);
  });
});

describe("表のタグ", () => {
  it("タグを外して空行で分け、th は太字の行にする", () => {
    const body =
      "<table>\n<thead><tr><th>前\n の形</th><th><b>後</b></th><th> </th></tr></thead>\n <tbody><tr><td>\n\n    A\n</td><td>B</td></tr></tbody>\n</table>\n次";
    expect(read(body)).toEqual(["**前 の形**\n\n**後**\n\nA\n\nB\n\n次"]);
    expect(read("<th>**太い**</th>")).toEqual(["**太い**"]);
    expect(read("前<th>閉じ忘れ")).toEqual(["前\n\n**閉じ忘れ**"]);
    expect(read("<th>題<details>中")).toEqual(["**題**", { fold: "", parts: ["中"] }]);
    expect(read("<b> </b> <th>見出し</th> 前 <th>次の語</th>")).toEqual(["**見出し**\n\n前\n\n**次の語**"]);
  });
});

describe("そのほかのタグ", () => {
  it("改行・画像・外すだけのタグ・コメント", () => {
    expect(read("a<br>b<br />c")).toEqual(["a\nb\nc"]);
    expect(read('<img alt="画[面]" src="https://x/a (1).png">')).toEqual(["[画\\[面\\]](https://x/a%20%281%29.png)"]);
    expect(read("<img src='https://x/a.png'/>")).toEqual(["[https://x/a.png](https://x/a.png)"]);
    expect(read("<img alt=代わり>")).toEqual(["代わり"]);
    expect(read('<p align="center"><a href="https://x">字</a> <KBD>k</KBD></p>')).toEqual(["字 k"]);
    expect(read("a<!-- 消す\n<br> -->b")).toEqual(["ab"]);
    expect(read("閉じない <!-- は残る")).toEqual(["閉じない <!-- は残る"]);
  });

  it("知らないタグと <ブランチ名> の書き方は残す", () => {
    const body = "git switch <ブランチ名> と <name> と <https://example.test> と a < b";
    expect(read(body)).toEqual([body]);
  });

  it("空の字の部分は作らない", () => {
    expect(read("")).toEqual([]);
    expect(read("<p> </p>\n\n<!-- x -->\n")).toEqual([]);
  });
});

describe("性質", () => {
  const word = fc.stringMatching(/^w[a-z]{1,5}w$/);
  const noise = fc.constantFrom("<br>", "<p>", "</div>", "<!-- zz -->", "\n", "\n\n", "<tr>", "<td>", "</table>");
  type Node = { readonly source: string; readonly words: readonly string[] };
  const leaf: fc.Arbitrary<Node> = fc.oneof(
    word.map((w): Node => ({ source: w, words: [w] })),
    word.map((w): Node => ({ source: `<th>${w}</th>`, words: [w] })),
    word.map((w): Node => ({ source: `\n${fence}\n${w}\n${fence}\n`, words: [w] })),
    noise.map((source): Node => ({ source, words: [] })),
    fc.constant<Node>({ source: `\n${fence}mermaid\nzz\n${fence}\n`, words: [] }),
  );
  const tree = fc.letrec<{ node: Node }>((tie) => ({
    node: fc.oneof(
      { maxDepth: 4, withCrossShrink: true },
      leaf,
      fc.tuple(word, fc.array(tie("node"), { maxLength: 3 })).map(([title, children]) => ({
        source: `<details><summary>${title}</summary> ${children.map((c) => c.source).join(" ")} </details>`,
        words: [title, ...children.flatMap((c) => c.words)],
      })),
    ),
  })).node;

  const flat = (part: Plain): string => {
    if (typeof part === "string") {
      return part;
    }
    return "fold" in part ? `${part.fold} ${part.parts.map(flat).join(" ")}` : "";
  };

  it("タグと図とコメントを除いた字が、順番どおり全部残る", () => {
    fc.assert(
      fc.property(fc.array(tree, { maxLength: 8 }), (nodes) => {
        const out = read(nodes.map((n) => n.source).join(" "))
          .map(flat)
          .join(" ");
        expect(out.match(/w[a-z]{1,5}w|zz/g) ?? []).toEqual(nodes.flatMap((n) => n.words));
      }),
    );
  });

  it("どんな字でも落ちない", () => {
    const piece = fc.constantFrom(
      "<",
      ">",
      "/",
      "details",
      "summary",
      "th",
      "`",
      "~~~",
      "```",
      "<!--",
      "-->",
      "\n",
      '"',
      " ",
      "a",
    );
    fc.assert(
      fc.property(
        fc.oneof(
          fc.string(),
          fc.array(piece, { maxLength: 40 }).map((p) => p.join("")),
        ),
        (body) => {
          expect(() => bodyParts(body)).not.toThrow();
        },
      ),
    );
  });
});

describe("解説動画の目印", () => {
  const url = "https://github.com/user-attachments/assets/0123";
  const block = (eol: string): string =>
    [
      "<!-- loop-board:video:start head=ab12 -->",
      "## 解説動画",
      "",
      `![](${url})`,
      "",
      "<!-- loop-board:video:end -->",
    ].join(eol);

  it("間を1つの動画にして、URL も目印も見出しも出さない", () => {
    for (const eol of ["\n", "\r\n"]) {
      const parts = read(`${block(eol)}${eol}人の本文`);
      expect(parts).toEqual([{ video: true }, "人の本文"]);
      expect(JSON.stringify(parts)).not.toMatch(/loop-board|user-attachments|解説動画/);
    }
    expect(read(`前\n${block("\n")}`)).toEqual(["前", { video: true }]);
    expect(read(`<details>${block("\n")}`)).not.toContainEqual({ video: true });
  });

  it("コードの囲みの中の目印は、字のまま残す", () => {
    const fenced = `${fence}\n${block("\n")}\n${fence}`;
    expect(read(fenced)).toEqual([fenced]);
  });

  it("行の頭に無い目印や、終わりの無い目印は、ただのコメントにする", () => {
    expect(read("字 <!-- loop-board:video:start head=a --> 中 <!-- loop-board:video:end -->")).toEqual(["字  中"]);
    expect(read("<!-- loop-board:video:start head=a -->\n中")).toEqual(["中"]);
    expect(read("<!-- ほかのコメント -->中")).toEqual(["中"]);
  });
});
