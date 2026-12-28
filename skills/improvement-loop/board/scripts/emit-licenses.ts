import { readFileSync, rmSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { z } from "zod";

const OUT = join("dist", "THIRD-PARTY-LICENSES.txt");
const BUNDLED = join("dist", "bundled-licenses.json");
const FONT_LICENSES = [{ name: "JetBrains Mono", file: "jetbrains-mono.LICENSE.txt" }];
const bundledSchema = z.array(
  z.object({ name: z.string(), version: z.string(), identifier: z.string().optional(), text: z.string().optional() }),
);

const COPYRIGHT_LINES: Readonly<Record<string, string>> = {
  "@astryxdesign/core": "Copyright (c) 2026 Meta Platforms, Inc.",
  "@astryxdesign/theme-matcha": "Copyright (c) 2026 Meta Platforms, Inc.",
  "@stylexjs/stylex": "Copyright (c) Meta Platforms, Inc. and affiliates.",
  "react-compiler-runtime": "Copyright (c) Meta Platforms, Inc. and affiliates.",
};

/** 著作権の行なしで配ると MIT の条件に反するため、npm に文の無い物は、元のリポジトリの行を react の文に入れて作る */
function mitText(name: string, identifier: string | undefined): string {
  const copyright = COPYRIGHT_LINES[name];
  if (copyright === undefined || identifier !== "MIT") {
    throw new Error(
      `${name}: 配る画面に入るのに、ライセンスの文が無い（DE3）。MIT なら、元のリポジトリの LICENSE の著作権の行を emit-licenses.ts に足す`,
    );
  }
  const text = readFileSync(join("node_modules", "react", "LICENSE"), "utf8").trim();
  return text.replace(/^Copyright .*$/m, copyright);
}

/** 一覧を手で並べると、後から混ざったライブラリの文が漏れるため、vite が実際に混ぜた物から作る（DE3） */
function main(): number {
  const parts = bundledSchema
    .parse(JSON.parse(readFileSync(BUNDLED, "utf8")))
    .map(
      (p) => `== ${p.name} ${p.version} (${p.identifier ?? "unknown"})\n\n${p.text || mitText(p.name, p.identifier)}`,
    );
  for (const font of FONT_LICENSES) {
    const fontPath = join("node_modules", "@astryxdesign/theme-matcha/fonts", font.file);
    parts.push(`== ${font.name} font (SIL OPEN FONT LICENSE 1.1)\n\n${readFileSync(fontPath, "utf8").trim()}`);
  }
  writeFileSync(OUT, `${parts.join("\n\n")}\n`);
  rmSync(BUNDLED);
  return 0;
}

process.exit(main());
