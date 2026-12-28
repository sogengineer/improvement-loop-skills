import { readdirSync, readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const css = (name: string): string =>
  readFileSync(new URL(`../../src/interface/theme/${name}`, import.meta.url), "utf8");

/** 規則の本体（{ … }）を選択子から取り出す。ブラウザの描きは測れないので、崩れの原因になる宣言を字面で見る */
function rule(text: string, selector: string): string {
  const at = text.indexOf(`${selector} {`);
  expect(at, `${selector} が無い`).toBeGreaterThanOrEqual(0);
  return text.slice(at, text.indexOf("}", at));
}

describe("崩れを起こした CSS の宣言", () => {
  it("光る要素に焦点が来たら、包みの外に焦点の枠を出す", () => {
    const light = rule(css("spin-light.css"), ".lb-light[data-light]:has(:focus-visible)");
    expect(light).toMatch(/outline: var\(--focus-outline-width\)/);
  });

  it("テーマの上書きは theme-overrides.css の1か所だけ（見出しの行間3つとボタンの角丸）", () => {
    const text = css("theme-overrides.css");
    expect([...text.matchAll(/--text-heading-(\d)-leading: 1\.3;/g)].map((m) => m[1])).toEqual(["1", "2", "3"]);
    expect(rule(text, "[data-astryx-theme] .astryx-button")).toMatch(/border-radius: var\(--board-radius\)/);
    for (const name of ["board.css", "shell.css", "kanban.css", "route-map.css", "status-mark.css", "spin-light.css"]) {
      expect(css(name), name).not.toMatch(/--text-heading-|\.astryx-button/);
    }
  });
});

/** 選択子の並びを「,」で分ける。:is() の中の「,」では分けない */
const selectorsOf = (list: string): readonly string[] => list.split(/,(?![^(]*\))/).map((one) => one.trim());
const lastOf = (selector: string): string => selector.split(/\s*[>+~]\s*|\s+(?![^(]*\))/).at(-1) ?? "";
const HEADING = /^(h[123](?![\w-])|:is\([^)]*\bh[123]\b[^)]*\))/;

/** 選択子1つずつと規則の本体を、書いた順に並べる */
const rulesOf = (name: string) =>
  [...css(name).matchAll(/([^{}]+)\{([^{}]*)\}/g)].flatMap(([, list = "", body = ""]) =>
    selectorsOf(list).map((selector) => ({ name, selector, last: lastOf(selector), body })),
  );
const FILES = readdirSync(new URL("../../src/interface/theme/", import.meta.url))
  .filter((name) => name.endsWith(".css"))
  .map(rulesOf);

describe("見出しの行間", () => {
  it("h1・h2・h3 を指す規則は line-height を書かず、テーマの値を使う", () => {
    const found = FILES.flat().filter((one) => HEADING.test(one.last));
    expect(found.length).toBeGreaterThan(0);
    expect(found.filter((one) => /(^|[;\s])line-height\s*:/.test(one.body))).toEqual([]);
  });
});

describe("押している間の見た目", () => {
  const classOf = (last: string): string => /^\.[\w-]+/.exec(last)?.[0] ?? last;
  const active = FILES.flatMap((rules) =>
    rules.flatMap((one, at) => (one.last.endsWith(":active") ? [{ one, later: rules.slice(at + 1) }] : [])),
  );

  it.each([".lb-card", ".lb-nav-link", ".lb-view-link", ".lb-stop"])(
    "%s は、押している間、地に薄い色を重ねる",
    (name) => {
      const bodies = active.filter(({ one }) => classOf(one.last) === name).map(({ one }) => one.body);
      expect(bodies.length).toBeGreaterThan(0);
      for (const body of bodies) {
        expect(body).toContain("background-image: linear-gradient(var(--color-overlay-pressed) 0 0)");
      }
    },
  );

  it("同じ物の地を決める規則より後に書く。前に書くと、選んでいる物を押しても何も変わらない", () => {
    const hidden = active.flatMap(({ one, later }) =>
      later
        .filter((rule) => classOf(rule.last) === classOf(one.last) && /(^|[;\s])background\s*:/.test(rule.body))
        .map((rule) => `${rule.name}: ${rule.selector} が ${one.selector} を消す`),
    );
    expect(hidden).toEqual([]);
  });
});

describe("入口の HTML", () => {
  it("アイコンを自分で指定し、favicon.ico を取りに行かせない", () => {
    const html = readFileSync(new URL("../../index.html", import.meta.url), "utf8");
    expect(html).toContain('<link rel="icon" href="data:," />');
  });
});
