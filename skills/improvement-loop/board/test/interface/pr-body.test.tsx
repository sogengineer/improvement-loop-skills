import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { PrBody } from "@/interface/parts/PrBody";
import { themePullsWith } from "../support/boards";

afterEach(cleanup);

const PR_URL = "https://github.com/example/ouchi-app/pull/226";

function show(body: string, url: string | null = PR_URL): HTMLElement {
  const parts = themePullsWith({ body }).pulls[0]?.body ?? [];
  return render(<PrBody parts={parts} url={url} top={4} />).container;
}

const hrefs = (root: ParentNode): readonly (string | null)[] =>
  [...root.querySelectorAll("a")].map((a) => a.getAttribute("href"));

describe("PR の本文", () => {
  it("見出しは # からでも ## からでも h4 に始まり、深さを飛ばさない", () => {
    show("# 大\n\n## 中\n\n### 小\n\n#### 細");
    const levels = screen.getAllByRole("heading").map((h) => h.getAttribute("aria-level") ?? h.tagName.slice(1));
    expect(levels).toEqual(["4", "4", "5", "6"]);
  });

  it("畳みは閉じて始まり、押すと開く。題が無い畳みにも名がある", async () => {
    show("<details><summary>背景</summary>\n\n中の字\n\n</details>\n\n<details>\n\n題なし\n\n</details>\n");
    const fold = screen.getByRole("button", { name: "背景" });
    expect(fold.getAttribute("aria-expanded")).toBe("false");
    await userEvent.click(fold);
    expect(fold.getAttribute("aria-expanded")).toBe("true");
    expect(screen.getByText("中の字")).toBeDefined();
    expect(screen.getByRole("button", { name: "詳細" })).toBeDefined();
  });

  it("図は描かず、GitHub へのリンクにする。URL が無ければ字だけにする", () => {
    const body = "```mermaid\nflowchart LR\n a-->b\n```\n";
    const drawn = show(body);
    expect(hrefs(drawn)).toEqual([PR_URL]);
    expect(drawn.textContent).not.toContain("flowchart");
    cleanup();
    const plain = show(body, null);
    expect(hrefs(plain)).toEqual([]);
    expect(plain.textContent).toContain("図は GitHub で見られます");
  });

  it("画像は出さずにリンクにし、画像のリンクは1つのリンクにまとめる", () => {
    const root = show("![前](https://example.com/a.png)\n\n[![後](https://example.com/b.png)](https://example.com/c)");
    expect(root.querySelector("img")).toBeNull();
    expect(hrefs(root)).toEqual(["https://example.com/a.png", "https://example.com/c"]);
    expect(root.querySelector("a a")).toBeNull();
  });

  it("外へのリンクは新しいタブで開き、rel を付ける", () => {
    const [link] = show("[相談](https://github.com/example/ouchi-app/issues/9)").querySelectorAll("a");
    expect(link?.target).toBe("_blank");
    expect(link?.rel).toContain("noopener");
  });

  for (const target of [
    "javascript:alert(1)",
    "JaVaScRiPt:alert(1)",
    "java&#115;cript:alert(1)",
    " javascript:alert(1)",
    "vbscript:x",
    "data:text/html,<b>x</b>",
    "file:///etc/hosts",
    "//example.com/x",
    "docs/a.html",
    "#here",
  ]) {
    it(`押せる形にしない宛先: ${target}`, () => {
      const root = show(`[字](${target})\n\n[参照][a]\n\n![絵](${target})\n\n<${target}>\n\n[a]: ${target}\n`);
      expect(hrefs(root)).toEqual([]);
      expect(root.querySelector("img")).toBeNull();
    });
  }

  it("生の HTML を要素にしない", () => {
    const root = show(
      '<a href="javascript:alert(1)">x</a>\n\n<img src=x onerror=alert(1)>\n\n<script>alert(1)</script>',
    );
    expect(root.querySelector("a, img, script, [onerror]")).toBeNull();
  });
});
