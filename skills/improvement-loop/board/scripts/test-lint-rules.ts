import { spawnSync } from "node:child_process";
import {
  cpSync,
  existsSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  statSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join, relative } from "node:path";
import JSON5 from "json5";
import { z } from "zod";
import { uiTestProblems } from "./check-policy.ts";

const CASES = "lint/tests";
const KINDS = ["hit", "miss"] as const;
const expectSchema = z.object({
  tool: z.enum(["biome", "oxlint", "tsc", "comments", "styles", "uiTests"]).default("biome"),
  category: z.string(),
  message: z.string().optional(),
  project: z.string().optional(),
  count: z.number().int().positive().optional(),
});
type Expected = z.infer<typeof expectSchema>;

const REQUIRED_SAMPLES: readonly Pick<Expected, "tool" | "category">[] = [
  { tool: "comments", category: "suppressionWithoutReason" },
  { tool: "uiTests", category: "TS8" },
];
type Finding = { file: string; category: string; message: string };

const biomeReportSchema = z.object({
  diagnostics: z.array(
    z.object({
      category: z.string().optional(),
      message: z.unknown(),
      location: z.object({ path: z.unknown().optional() }).optional(),
    }),
  ),
});
const oxlintReportSchema = z.object({
  diagnostics: z.array(z.object({ code: z.string().optional(), message: z.string(), filename: z.string() })),
});
const TSC_LINE = /^(.+?)\(\d+,\d+\): error (TS\d+): (.*)$/;
const SCRIPT_LINE = /^(.+?):\d+: \[(\w+)\] (.*)$/;

function walk(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    return statSync(path).isDirectory() ? walk(path) : [path];
  });
}

function diagnosticPath(location: { path?: unknown } | undefined): string {
  const path = location?.path;
  if (typeof path === "string") {
    return path;
  }
  return typeof path === "object" && path !== null && "file" in path && typeof path.file === "string" ? path.file : "";
}

/** 見本は本物と同じ相対パス（hit/src/domain/… → src/domain/…）で読ませないと includes が当たらないため、種類のフォルダを根に見立てる */
function runBiome(root: string, work: string): Finding[] {
  const config = z.record(z.string(), z.unknown()).parse(JSON5.parse(readFileSync(join(root, "biome.jsonc"), "utf8")));
  config["$schema"] = undefined;
  config["vcs"] = { enabled: false };
  return KINDS.flatMap((kind) => {
    const base = join(work, kind);
    writeFileSync(join(base, "biome.json"), JSON.stringify(config));
    cpSync(join(root, "lint"), join(base, "lint"), { recursive: true, filter: (p) => !p.includes("/lint/tests") });
    const result = spawnSync(join(root, "node_modules/.bin/biome"), ["lint", "--reporter=json", "."], {
      cwd: base,
      encoding: "utf8",
      maxBuffer: 64 * 1024 * 1024,
    });
    return biomeReportSchema.parse(JSON.parse(result.stdout)).diagnostics.map((d) => ({
      file: join(kind, diagnosticPath(d.location)),
      category: d.category ?? "",
      message: JSON.stringify(d.message),
    }));
  });
}

function linkNodeModules(root: string, base: string): void {
  if (!existsSync(join(base, "node_modules"))) {
    symlinkSync(join(root, "node_modules"), join(base, "node_modules"));
  }
}

function runOxlint(root: string, work: string): Finding[] {
  return KINDS.flatMap((kind) => {
    const base = join(work, kind);
    cpSync(join(root, "tsconfig.json"), join(base, "tsconfig.json"));
    cpSync(join(root, ".oxlintrc.json"), join(base, ".oxlintrc.json"));
    linkNodeModules(root, base);
    const result = spawnSync(
      join(root, "node_modules/.bin/oxlint"),
      ["-c", ".oxlintrc.json", "--no-ignore", "--format", "json", "src"],
      {
        cwd: base,
        encoding: "utf8",
        maxBuffer: 64 * 1024 * 1024,
      },
    );
    return oxlintReportSchema.parse(JSON.parse(result.stdout)).diagnostics.map((d) => ({
      file: join(kind, d.filename),
      category: d.code ?? "",
      message: d.message,
    }));
  });
}

/** domain 用の tsconfig の include と lib が本物と同じでないと試験にならないため、本物の tsconfig を写して走らせる */
function runTsc(root: string, work: string, expected: Expected): Finding[] {
  const project = expected.project ?? "tsconfig.json";
  return KINDS.flatMap((kind) => {
    const base = join(work, kind);
    cpSync(join(root, "tsconfig.json"), join(base, "tsconfig.json"));
    cpSync(join(root, project), join(base, project));
    linkNodeModules(root, base);
    const result = spawnSync(join(root, "node_modules/.bin/tsc"), ["-p", project], { cwd: base, encoding: "utf8" });
    return `${result.stdout}${result.stderr}`.split("\n").flatMap((line) => {
      const m = TSC_LINE.exec(line.trim());
      return m === null ? [] : [{ file: join(kind, m[1] ?? ""), category: m[2] ?? "", message: m[3] ?? "" }];
    });
  });
}

function runScript(script: string): (root: string, work: string) => Finding[] {
  return (root, work) =>
    KINDS.flatMap((kind) => {
      const base = join(work, kind);
      const files = walk(base).map((f) => relative(base, f));
      const result = spawnSync("node", [join(root, "scripts", script), ...files], { cwd: base, encoding: "utf8" });
      return result.stderr.split("\n").flatMap((line) => {
        const m = SCRIPT_LINE.exec(line);
        return m === null ? [] : [{ file: join(kind, m[1] ?? ""), category: m[2] ?? "", message: m[3] ?? "" }];
      });
    });
}

function runUiTests(_root: string, work: string): Finding[] {
  return KINDS.flatMap((kind) => {
    const base = join(work, kind);
    const files = walk(base).map((f) => ({ path: relative(base, f), text: readFileSync(f, "utf8") }));
    return uiTestProblems(files).map((line) => {
      const [path = "", message = ""] = line.split(": ", 2);
      return { file: join(kind, path), category: /（(TS\d+)）/.exec(line)?.[1] ?? "", message };
    });
  });
}

const RUNNERS: Record<Expected["tool"], (root: string, work: string, expected: Expected) => Finding[]> = {
  biome: runBiome,
  oxlint: runOxlint,
  tsc: runTsc,
  comments: runScript("check-comments.ts"),
  styles: runScript("check-styles.ts"),
  uiTests: runUiTests,
};

function runCase(root: string, name: string): string[] {
  const caseDir = join(root, CASES, name);
  const expected = expectSchema.parse(JSON.parse(readFileSync(join(caseDir, "expect.json"), "utf8")));
  const work = mkdtempSync(join(tmpdir(), `lint-${name}-`));
  try {
    for (const kind of KINDS) {
      cpSync(join(caseDir, kind), join(work, kind), { recursive: true });
    }
    const matching = RUNNERS[expected.tool](root, work, expected).filter(
      (d) =>
        d.category === expected.category && (expected.message === undefined || d.message.includes(expected.message)),
    );
    return KINDS.flatMap((kind) =>
      walk(join(caseDir, kind))
        .map((f) => relative(caseDir, f))
        .flatMap((file) => {
          const hits = matching.filter((d) => d.file === file).length;
          if (kind === "hit" && expected.count !== undefined && hits !== expected.count) {
            return [
              `${name}: ${file} に ${expected.category} が ${String(hits)} 件（期待 ${String(expected.count)} 件）`,
            ];
          }
          if (kind === "hit" && hits === 0) {
            return [`${name}: ${file} に ${expected.tool} の ${expected.category} が当たらない（検査が鳴っていない）`];
          }
          return kind === "miss" && hits > 0
            ? [`${name}: ${file} に ${expected.category} が当たった（当たってはいけない例）`]
            : [];
        }),
    );
  } finally {
    rmSync(work, { recursive: true, force: true });
  }
}

/** 欠けた見本は写す所で例外になり、どの見本かが出ないため、走らせる前に名指しで落とす */
function missingKinds(root: string, name: string): string[] {
  const caseDir = join(root, CASES, name);
  const absent = KINDS.filter((kind) => !existsSync(join(caseDir, kind)) || walk(join(caseDir, kind)).length === 0);
  const noExpect = existsSync(join(caseDir, "expect.json")) ? [] : ["expect.json"];
  return [...absent, ...noExpect].map((part) => `${name}: ${part} が無い`);
}

function missingRequired(root: string, names: readonly string[]): string[] {
  const present = names
    .filter((name) => existsSync(join(root, CASES, name, "expect.json")))
    .map((name) => expectSchema.parse(JSON.parse(readFileSync(join(root, CASES, name, "expect.json"), "utf8"))));
  return REQUIRED_SAMPLES.filter((r) => !present.some((e) => e.tool === r.tool && e.category === r.category)).map(
    (r) => `${r.tool} の ${r.category} の見本が無い（${CASES} に hit・miss・expect.json を置く）`,
  );
}

/** 鳴らない検査は壊れているのと区別できないため、hit は必ず当たり miss は当たらないことを確かめる（TS6） */
function main(): number {
  const root = process.cwd();
  const names = existsSync(join(root, CASES)) ? readdirSync(join(root, CASES)) : [];
  const problems = [
    ...missingRequired(root, names),
    ...names.flatMap((name) => {
      const missing = missingKinds(root, name);
      return missing.length > 0 ? missing : runCase(root, name);
    }),
  ];
  if (problems.length > 0) {
    process.stderr.write(`${problems.join("\n")}\n`);
    return 1;
  }
  process.stdout.write(`検査の見本: ${names.length} 件すべて期待どおり\n`);
  return 0;
}

process.exit(main());
