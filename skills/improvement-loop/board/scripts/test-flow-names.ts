import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { distFontProblems, flowNameProblems, flowPackageNames } from "./check-policy.ts";

const LOCK = `
snapshots:

  '@xyflow/react@1.0.0(react@1)':
    dependencies:
      '@xyflow/system': 1.0.0
      react: 1

  '@xyflow/system@1.0.0':
    dependencies:
      d3-zoom: 3.0.0
      '@types/d3-zoom': 3.0.0

  d3-zoom@3.0.0:
    dependencies:
      d3-drag: 3.0.0

  d3-drag@3.0.0: {}
`;

const names = flowPackageNames(LOCK);
assert.deepEqual(names, ["@xyflow/react", "@xyflow/system", "d3-drag", "d3-zoom", "react"]);
assert.deepEqual(flowNameProblems(names), []);
assert.equal(flowNameProblems(flowPackageNames("")).length, 2);
assert.equal(flowNameProblems(["@xyflow/react", "@xyflow/system"]).length, 1);

assert.deepEqual(distFontProblems(["dist/assets/jetbrains-mono-latin-400-normal-aB_c-1.woff2", "dist/index.html"]), []);
assert.equal(distFontProblems(["dist/assets/dm-sans-latin-400-normal-x.woff2"]).length, 1);
assert.equal(distFontProblems(["dist/assets/playwrite-us-trad.woff2", "dist/assets/x.ttf"]).length, 2);

const real = flowPackageNames(readFileSync("pnpm-lock.yaml", "utf8"));
assert.deepEqual(flowNameProblems(real), [], "実際の lockfile から React Flow の配下が求まる");
process.stdout.write(`flow 名の検査の見本: ${String(real.length)} 件\n`);
