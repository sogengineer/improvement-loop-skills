import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { basename, dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { parseSync } from "vite";
import { z } from "zod";
import {
  ALLOWED_DEPENDENCIES,
  ALLOWED_LICENSES,
  FORBIDDEN_DEPENDENCIES,
  LICENSE_EXCEPTION_PREFIXES,
  LICENSE_EXCEPTIONS,
} from "./allowed-deps.ts";

type Placement = { readonly dir: string; readonly files: RegExp; readonly why: string };

export const PLACEMENTS: readonly Placement[] = [
  { dir: "src", files: /^main\.tsx$/, why: "src の直下は入口だけ" },
  {
    dir: "src/contract",
    files: /^(?:loop-board\.schema|loop-board\.types|free-text|pr-body)\.ts$/,
    why: "board.json の形は1か所",
  },
  { dir: "src/domain", files: /^[a-z][a-z0-9-]*\.ts$/, why: "純粋な規則" },
  { dir: "src/domain/views", files: /^[a-z][a-z0-9-]*\.view\.ts$/, why: "画面の場所ごとの見せる形" },
  { dir: "src/application", files: /^screen-state\.ts$/, why: "画面の状態は1つの reducer" },
  { dir: "src/application/ports", files: /^[a-z][a-z0-9-]*\.port\.ts$/, why: "外との口の型" },
  { dir: "src/application/use-cases", files: /^[a-z][a-z0-9-]*\.use-case\.ts$/, why: "手順" },
  { dir: "src/infrastructure", files: /^[a-z][a-z0-9-]*\.ts$/, why: "ブラウザの口の実体" },
  { dir: "src/interface/app", files: /^[A-Z][A-Za-z0-9]*\.tsx$/, why: "状態を持つ根" },
  { dir: "src/interface/screens", files: /^[A-Z][A-Za-z0-9]*Screen\.tsx$/, why: "画面は1つ" },
  { dir: "src/interface/parts", files: /^[A-Z][A-Za-z0-9]*\.tsx$/, why: "画面に共通の部品" },
  { dir: "src/interface/theme", files: /^(?:[A-Z][A-Za-z0-9]*\.tsx|[a-z][a-z0-9-]*\.css)$/, why: "テーマと CSS" },
  {
    dir: "src/interface/copy",
    files: /^ui-(?:labels|labels-en|copy|icons)\.ts$/,
    why: "画面の枠の言葉と、id からアイコンの形を引く表",
  },
  { dir: "src/composition", files: /^[a-z][a-z0-9-]*\.ts$/, why: "口を結ぶ" },
];

const REQUIRED_PROPERTY_TESTS = [
  "test/domain/route-map.property.test.ts",
  "test/domain/poll-delay.property.test.ts",
  "test/domain/kanban.property.test.ts",
];
const UI_TESTS: ReadonlyMap<string, string> = new Map([["test/interface/sends.test.tsx", "b163a58598a84202"]]);
const DRAWS =
  /^(?:react-dom|react-test-renderer|@testing-library\/react|@?vitest[/-]browser[\w-]*)(?:\/|$)|(?:^@|\/src)\/(?:interface\/(?!copy\/)|composition\/|main(?:\.|$))/;
const GLOB = /^\.glob\b[^(]*\(([^)]*)\)/;
const UI_TEST_WHY =
  "見た目はスクリーンショットで確かめるので、画面を組み立てるテストは足さない（TS8）。確かめたい判断は domain か application の純粋な関数に出し、ロジックのテストを書く";
const MIN_RELEASE_AGE_MINUTES = 10080;
const ASTRYX_SAME_VERSION = ["@astryxdesign/core", "@astryxdesign/theme-matcha", "@astryxdesign/cli"];
const EXACT_VERSION = /^\d+\.\d+\.\d+$/;
const LAYERS = ["contract", "domain", "application", "infrastructure", "interface", "composition"];

const packageSchema = z.object({
  packageManager: z.string(),
  dependencies: z.record(z.string(), z.string()),
  devDependencies: z.record(z.string(), z.string()),
});
const licensesSchema = z.record(z.string(), z.array(z.object({ name: z.string(), versions: z.array(z.string()) })));

function walk(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    return statSync(path).isDirectory() ? walk(path) : [path];
  });
}

/** 置き場の表に無い所へ置くと層の検査の範囲から外れうるため、表に無い置き場とファイル名を止める（FL1・FL2・NM1・NM2） */
export function placementProblems(paths: readonly string[]): string[] {
  return paths.flatMap((path) => {
    const row = PLACEMENTS.find((p) => p.dir === dirname(path));
    if (row === undefined) {
      return [`${path}: 置き場の表（scripts/check-policy.ts の PLACEMENTS）に無いフォルダ（FL1）`];
    }
    return row.files.test(basename(path))
      ? []
      : [`${path}: ${row.dir} に置ける名前の形と違う（${row.why}。FL2・NM1・NM2）`];
  });
}

/** 範囲つきの版は入れ直すたびに中身が変わりうるため、版を固定し、表に無い依存を止める（DE1・DE2・AX7） */
export function dependencyProblems(pkgText: string): string[] {
  const pkg = packageSchema.parse(JSON.parse(pkgText));
  const entries = [
    ...Object.entries(pkg.dependencies).map(([name, version]) => ({ name, version, dev: false })),
    ...Object.entries(pkg.devDependencies).map(([name, version]) => ({ name, version, dev: true })),
  ];
  const problems = entries.flatMap(({ name, version, dev }) => {
    const forbidden = FORBIDDEN_DEPENDENCIES[name];
    if (forbidden !== undefined) {
      return [`${name}: ${forbidden}（DE2）`];
    }
    const allowed = ALLOWED_DEPENDENCIES.find((d) => d.name === name);
    const out: string[] = [];
    if (allowed === undefined || allowed.dev !== dev) {
      out.push(`${name}: scripts/allowed-deps.ts の表に無い（DE2）。既存で足りないかを確かめ、理由を添えて表に足す`);
    }
    if (!EXACT_VERSION.test(version)) {
      out.push(`${name}@${version}: 版を固定する（DE1）`);
    }
    return out;
  });
  if (!/^pnpm@\d+\.\d+\.\d+$/.test(pkg.packageManager)) {
    problems.push("packageManager を pnpm@x.y.z で固定する（DE1）");
  }
  const astryx = new Set(ASTRYX_SAME_VERSION.map((n) => pkg.dependencies[n] ?? pkg.devDependencies[n]));
  if (astryx.size !== 1) {
    problems.push(`${ASTRYX_SAME_VERSION.join("・")} は同じ版にする（AX7）`);
  }
  return problems;
}

export function releaseAgeProblems(workspaceYaml: string): string[] {
  const m = /^minimumReleaseAge:\s*(\d+)\s*$/m.exec(workspaceYaml);
  return m !== null && Number(m[1]) >= MIN_RELEASE_AGE_MINUTES
    ? []
    : [`pnpm-workspace.yaml の minimumReleaseAge を ${MIN_RELEASE_AGE_MINUTES}（7日）以上にする（DE4）`];
}

/** init が AGENTS.md・CLAUDE.md に Astryx の案内を書き足すため、その跡が無いことで init を走らせていないと見る（AX6） */
export function astryxInitProblems(files: readonly { path: string; text: string }[]): string[] {
  return files
    .filter((f) => /(^|\/)(AGENTS|CLAUDE)\.md$/.test(f.path) && f.text.includes("@astryxdesign"))
    .map(
      (f) => `${f.path}: astryx init の書き足しがある（AX6）。init を走らせず、部品の文書は astryx component で引く`,
    );
}

function isLicenseException(name: string): boolean {
  return (
    Object.hasOwn(LICENSE_EXCEPTIONS, name) || Object.keys(LICENSE_EXCEPTION_PREFIXES).some((p) => name.startsWith(p))
  );
}

export function licenseProblems(licensesJson: string): string[] {
  return Object.entries(licensesSchema.parse(JSON.parse(licensesJson))).flatMap(([license, pkgs]) =>
    ALLOWED_LICENSES.has(license)
      ? []
      : pkgs
          .filter((p) => !isLicenseException(p.name))
          .map((p) => `${p.name}@${p.versions.join(",")}: ライセンス ${license} は許す一覧に無い（DE3）`),
  );
}

/** 別名の表が tsconfig と vite で食い違うと tsc は通って組み立てが落ちるため、層の名前の一致を見る */
export function aliasProblems(tsconfig: string, viteConfig: string): string[] {
  return LAYERS.flatMap((layer) => {
    const inTs = tsconfig.includes(`"@/${layer}/*"`);
    const inVite = viteConfig.includes(`"@/${layer}"`);
    return inTs && inVite ? [] : [`層 ${layer} の別名が tsconfig.json と vite.config.ts で揃っていない`];
  });
}

export function requiredTestProblems(exists: (path: string) => boolean, read: (path: string) => string): string[] {
  return REQUIRED_PROPERTY_TESTS.flatMap((path) =>
    exists(path) && read(path).includes("fc.assert") ? [] : [`${path}: 性質テスト（fc.assert）が要る（TS2）`],
  );
}

/** 読み込む先。字で書いていない import は先が分からないので null、glob は見本の JSON だけを許すので、ほかの形は null */
function importsOf(path: string, text: string): readonly (string | null)[] {
  const { staticImports, staticExports, dynamicImports, importMetas } = parseSync(path, text).module;
  const literal = (start: number, end: number): string | null =>
    /^(["'`])([^$]*)\1$/.exec(text.slice(start, end))?.[2] ?? null;
  const globs = importMetas.flatMap(({ end }) => GLOB.exec(text.slice(end))?.[1] ?? []);
  return [
    ...staticImports.map((one) => one.moduleRequest.value),
    ...staticExports.flatMap(({ entries }) => entries.flatMap((entry) => entry.moduleRequest?.value ?? [])),
    ...dynamicImports.map(({ moduleRequest: { start, end } }) => literal(start, end)),
    ...globs
      .flatMap((args) => [...args.matchAll(/["'`]([^"'`]*\/[^"'`]*)["'`]/g)])
      .flatMap(([, glob = ""]) => (glob.endsWith(".json") ? [] : [null])),
  ];
}

/** 名前だけを見ると *.test.ts に替えて足せるため、読み込む先を見る。許したファイルは中身ごと固める（TS8） */
export function uiTestProblems(files: readonly { path: string; text: string }[]): string[] {
  return files.flatMap(({ path, text }) => {
    const fixed = UI_TESTS.get(path);
    if (fixed !== undefined) {
      const hash = createHash("sha256").update(text).digest("hex").slice(0, 16);
      return hash === fixed ? [] : [`${path}: 中身が表 UI_TESTS（${fixed}）と違う（今は ${hash}）。${UI_TEST_WHY}`];
    }
    const draws = /\.[cm]?[jt]sx?$/.test(path) && importsOf(path, text).some((to) => to === null || DRAWS.test(to));
    return draws ? [`${path}: ${UI_TEST_WHY}`] : [];
  });
}

export function htmlProblems(indexHtml: string): string[] {
  return /<html[^>]*\blang="en"/.test(indexHtml) ? [] : ['index.html の <html> に lang="en" を付ける（AC5）'];
}

/** 画面は手元で完結させるため、組み立てた後のファイルが外の URL を読まないことを確かめる（DE6） */
export function distProblems(files: readonly { path: string; text: string }[]): string[] {
  const external = /(?:src|href)\s*=\s*["']https?:|@import\s+(?:url\()?["']?https?:|\bimport\s*\(?\s*["']https?:/;
  return files.filter((f) => external.test(f.text)).map((f) => `${f.path}: 外の URL を読んでいる（DE6）`);
}

function git(args: string[]): string {
  return execFileSync("git", args, { encoding: "utf8" });
}

function sourceChecks(): string[] {
  const src = walk("src");
  const tests = walk("test").map((path) => ({ path, text: readFileSync(path, "utf8") }));
  const repoRoot = git(["rev-parse", "--show-toplevel"]).trim();
  const docs = git(["-C", repoRoot, "ls-files", "-z", "--", "*AGENTS.md", "*CLAUDE.md"])
    .split("\0")
    .filter((p) => p !== "")
    .map((p) => ({ path: p, text: readFileSync(join(repoRoot, p), "utf8") }));
  return [
    ...placementProblems(src),
    ...dependencyProblems(readFileSync("package.json", "utf8")),
    ...releaseAgeProblems(readFileSync("pnpm-workspace.yaml", "utf8")),
    ...astryxInitProblems(docs),
    ...licenseProblems(
      execFileSync(process.env["npm_execpath"] ?? "pnpm", ["licenses", "list", "--json"], { encoding: "utf8" }),
    ),
    ...aliasProblems(readFileSync("tsconfig.json", "utf8"), readFileSync("vite.config.ts", "utf8")),
    ...requiredTestProblems(existsSync, (p) => readFileSync(p, "utf8")),
    ...uiTestProblems(tests),
    ...htmlProblems(readFileSync("index.html", "utf8")),
  ];
}

export const LICENSE_FILE = "THIRD-PARTY-LICENSES.txt";
const LICENSE_FILE_MUST_MENTION = [
  "SIL OPEN FONT LICENSE",
  "react",
  "react-dom",
  "@astryxdesign/core",
  "lucide-react",
  "zod",
];
const FLOW_ROOT = "@xyflow/react";

/** lockfile の snapshots から、パッケージ1つ（名前@版（peer の印））が実行時に頼る名前を引く。型だけの @types は配らないので数えない */
function lockDependencies(lock: string): Map<string, string[]> {
  const snapshots = lock.slice(lock.indexOf("\nsnapshots:\n"));
  const table = new Map<string, string[]>();
  for (const block of snapshots.split(/\n\n+/)) {
    const lines = block.split("\n").filter((l) => l !== "");
    const head = /^ {2}'?((?:@[^/']+\/)?[^@'\s]+)@[^:]*:/.exec(lines[0] ?? "")?.[1];
    if (head !== undefined) {
      const at = lines.indexOf("    dependencies:");
      const names = lines
        .slice(at < 0 ? lines.length : at + 1)
        .flatMap((l) => /^ {6}'?((?:@[^/']+\/)?[^@'\s:]+)'?:/.exec(l)?.[1] ?? [])
        .filter((n) => !n.startsWith("@types/"));
      table.set(head, [...(table.get(head) ?? []), ...names]);
    }
  }
  return table;
}

/** lockfile で @xyflow/react の配下（実行時に頼る名前を辿った全部）の名前。ライセンスの文に要る物を、手で並べずに求める */
export function flowPackageNames(lock: string): string[] {
  const table = lockDependencies(lock);
  const seen = new Set<string>();
  const queue = [FLOW_ROOT];
  for (let name = queue.pop(); name !== undefined; name = queue.pop()) {
    if (!seen.has(name)) {
      seen.add(name);
      queue.push(...(table.get(name) ?? []));
    }
  }
  return [...seen].toSorted((a, b) => a.localeCompare(b));
}

const FLOW_MUST_INCLUDE = ["@xyflow/system", "d3-zoom"];

/** 求めた名前に React Flow の配下が実際に入っていることを確かめる。入っていなければ lockfile の読み方が壊れている（DE3） */
export function flowNameProblems(names: readonly string[]): string[] {
  return [FLOW_ROOT, ...FLOW_MUST_INCLUDE]
    .filter((n) => !names.includes(n))
    .map(
      (n) => `pnpm-lock.yaml: ${n} が React Flow の配下として求まらない（DE3）。lockDependencies の読み方を確かめる`,
    );
}

/** 配る dist に第三者のライセンスの文が入っていることを確かめる（DE3）。React Flow 配下は lockfile から求めた名前の全部 */
export function licenseFileProblems(
  files: readonly { path: string; text: string }[],
  flowNames: readonly string[],
): string[] {
  const file = files.find((f) => f.path === join("dist", LICENSE_FILE));
  if (file === undefined) {
    return [`dist/${LICENSE_FILE}: 第三者のライセンスの文が無い（DE3）。pnpm run build で出す`];
  }
  const must = [...LICENSE_FILE_MUST_MENTION, ...flowNames.map((n) => `== ${n} `)];
  return must
    .filter((m) => !file.text.includes(m))
    .map((m) => `dist/${LICENSE_FILE}: ${m.replace(/^== | $/g, "")} のライセンスの文が無い（DE3）`);
}

/** dist の字の形は、ライセンスの文を入れた JetBrains Mono だけ（DE3）。ほかの書体は端末のものを使い、配らない */
export function distFontProblems(paths: readonly string[]): string[] {
  return paths
    .filter((path) => /\.(?:woff2?|ttf|otf)$/.test(path))
    .filter((path) => !/^jetbrains-mono-[\w-]+\.woff2$/.test(basename(path)))
    .map((path) => `${path}: JetBrains Mono 以外の字の形を配らない（DE3）。ライセンスの文が無い`);
}

/** 組み立てた後の dist の検査。dist は git に無いので src との差分は見ない（CONVENTIONS.md 18章） */
function distChecks(): string[] {
  const paths = walk("dist");
  const files = paths
    .filter((path) => !/\.(?:woff2?|ttf|otf)$/.test(path))
    .map((path) => ({ path, text: readFileSync(path, "utf8") }));
  const flowNames = flowPackageNames(readFileSync("pnpm-lock.yaml", "utf8"));
  return [
    ...distProblems(files),
    ...distFontProblems(paths),
    ...flowNameProblems(flowNames),
    ...licenseFileProblems(files, flowNames),
  ];
}

function main(): number {
  const problems = process.argv.includes("--dist") ? distChecks() : sourceChecks();
  if (problems.length > 0) {
    process.stderr.write(`${problems.join("\n")}\n\n方針の検査: ${problems.length} 件\n`);
    return 1;
  }
  return 0;
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  process.exit(main());
}
